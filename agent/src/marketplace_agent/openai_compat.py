"""Talk to an OpenAI-compatible chat endpoint (Ollama, Gemini) in the Messages API shape.

assistant.py and extract.py build Anthropic-style requests and read Anthropic-style
responses. This adapter translates both ways, so they do not know which model answers.
"""

import json
import re
from collections.abc import Iterator
from types import SimpleNamespace
from typing import Any

import httpx2

from marketplace_agent.extract import ExtractionError, InvalidOutputError

# A local model can take a while to load and answer.
TIMEOUT = httpx2.Timeout(120.0, connect=10.0)

# finish_reason (OpenAI) -> stop_reason (Messages API). Anything else is passed on as it is,
# and the callers reject it as unexpected.
_STOP_REASONS = {"stop": "end_turn", "length": "max_tokens", "content_filter": "refusal"}


class LLMError(ExtractionError):
    """The model API failed. The message never holds the request or the response body.

    Attributes:
        status: the HTTP status, or None when no answer arrived (network failure).
        retry_after: seconds the provider asked us to wait, if it said so.
    """

    def __init__(
        self, message: str, status: int | None = None, retry_after: float | None = None
    ) -> None:
        """Describe the failure.

        Args:
            message: fixed text; never the body.
            status: the HTTP status, if there was one.
            retry_after: the parsed Retry-After header, if there was one.
        """
        super().__init__(message)
        self.status = status
        self.retry_after = retry_after


def parse_retry_after(value: str | None) -> float | None:
    """Read a Retry-After header.

    Args:
        value: the header text, if any.

    Returns:
        Seconds for a plain number. None for a missing, negative, non-finite or HTTP-date
        value: a date needs a trusted clock, and we would rather use our own backoff.
    """
    if value is None:
        return None
    try:
        seconds = float(value.strip())
    except ValueError:
        return None
    # inf and nan parse as floats; neither is a usable wait.
    return seconds if 0 <= seconds < float("inf") else None


# A protobuf Duration as Google writes it: seconds, maybe with decimals, then "s". ASCII
# digits only: \d would also take digits of other scripts. Any number of digits matches, so
# a huge hint is read as huge (and the retry gives up) instead of as "no hint" (and retries).
_DURATION = re.compile(r"[0-9]+(?:\.[0-9]{1,9})?s")
# float() of a very long digit string is inf; this keeps the result finite and still far
# above any wait we would sleep.
_HUGE_SECONDS = 1e9
# An error body is a few hundred bytes. Anything larger is not worth parsing for a hint.
_MAX_ERROR_BODY = 65_536
# Gemini cuts retryDelay down to whole seconds (a message saying "retry in 4.81s" came with
# "4s"; a wait under one second comes as "0s"), so waiting exactly the hint can be early.
RETRY_DELAY_MARGIN = 1.0


def _retry_info_delay(details: Any) -> float | None:
    """Find the RetryInfo entry of a Google error and read its delay.

    Args:
        details: the `error.details` value; anything may arrive.

    Returns:
        Seconds, or None when there is no well-formed RetryInfo.
    """
    if not isinstance(details, list):
        return None
    for item in details:
        if not isinstance(item, dict) or not str(item.get("@type", "")).endswith("RetryInfo"):
            continue
        delay = item.get("retryDelay")
        if isinstance(delay, str) and _DURATION.fullmatch(delay):
            return min(float(delay[:-1]), _HUGE_SECONDS)
    return None


def parse_retry_delay(body: str) -> float | None:
    """Read the wait Gemini puts in a 429 body, where it sends no Retry-After header.

    The body is a JSON array holding one object, or that object alone; the hint is
    `error.details[].retryDelay` of the entry typed RetryInfo, for example "4s".

    Args:
        body: the response text. Untrusted: it is parsed, never logged or kept.

    Returns:
        Seconds, or None when there is no usable hint or the body is not what we expect.
    """
    if len(body) > _MAX_ERROR_BODY:
        return None
    try:
        data = json.loads(body)
    except (ValueError, RecursionError):
        return None
    if isinstance(data, list) and data:
        data = data[0]
    error = data.get("error") if isinstance(data, dict) else None
    return _retry_info_delay(error.get("details")) if isinstance(error, dict) else None


def hinted_wait(body: str) -> float | None:
    """Turn the hint in a 429 body into a wait we can trust.

    Args:
        body: the response text.

    Returns:
        The hint plus RETRY_DELAY_MARGIN, or None when the body holds no hint.
    """
    delay = parse_retry_delay(body)
    return None if delay is None else delay + RETRY_DELAY_MARGIN


def _field(block: Any, name: str) -> Any:
    """Read a field from a content block that is a dict or an object.

    Args:
        block: a content block. Our own tool results are dicts; model replies are objects.
        name: the field.

    Returns:
        The value.
    """
    if isinstance(block, dict):
        return block[name]
    return getattr(block, name)


def _chat_tool_call(block: Any) -> dict[str, Any]:
    """Translate one tool_use block back into a chat tool call.

    Args:
        block: a tool_use block made by _tool_use_block.

    Returns:
        A chat tool call. Provider extras are sent back unchanged: Gemini 3 rejects the
        next request when its thought_signature is missing.
    """
    call: dict[str, Any] = {
        "id": _field(block, "id"),
        "type": "function",
        "function": {
            "name": _field(block, "name"),
            "arguments": json.dumps(_field(block, "input"), ensure_ascii=False),
        },
    }
    extra = getattr(block, "extra_content", None)
    if extra:
        call["extra_content"] = extra
    return call


def _assistant_message(content: Any) -> dict[str, Any]:
    """Translate one assistant turn.

    Args:
        content: a string, or the content blocks of an earlier reply.

    Returns:
        A chat message. Blocks that have no counterpart, such as thinking, are dropped.
    """
    if isinstance(content, str):
        return {"role": "assistant", "content": content}
    texts = [_field(block, "text") for block in content if _field(block, "type") == "text"]
    calls = [_chat_tool_call(block) for block in content if _field(block, "type") == "tool_use"]
    message: dict[str, Any] = {"role": "assistant", "content": "\n".join(texts) or None}
    if calls:
        message["tool_calls"] = calls
    return message


def _user_messages(content: Any) -> list[dict[str, Any]]:
    """Translate one user turn.

    Args:
        content: a string, or tool_result blocks.

    Returns:
        One user message, or one "tool" message per result.
    """
    if isinstance(content, str):
        return [{"role": "user", "content": content}]
    return [
        {
            "role": "tool",
            "tool_call_id": block["tool_use_id"],
            # There is no is_error flag in this format, so say it in the text.
            "content": ("Error: " if block.get("is_error") else "") + block["content"],
        }
        for block in content
    ]


def to_chat_messages(system: str, messages: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """Translate a whole conversation.

    Args:
        system: the system prompt.
        messages: Messages API messages.

    Returns:
        Chat messages, system prompt first.
    """
    chat: list[dict[str, Any]] = [{"role": "system", "content": system}]
    for message in messages:
        if message["role"] == "assistant":
            chat.append(_assistant_message(message["content"]))
        else:
            chat.extend(_user_messages(message["content"]))
    return chat


def _strip_additional_properties(schema: Any) -> Any:
    """Remove "additionalProperties" everywhere in a JSON schema.

    Args:
        schema: a schema, or a part of one.

    Returns:
        A copy without the key. Not every provider accepts it, and tools.py already
        rejects extra fields itself (extra="forbid").
    """
    if isinstance(schema, dict):
        return {
            key: _strip_additional_properties(value)
            for key, value in schema.items()
            if key != "additionalProperties"
        }
    if isinstance(schema, list):
        return [_strip_additional_properties(item) for item in schema]
    return schema


def to_chat_tools(tools: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """Translate tool definitions.

    Args:
        tools: Messages API tool definitions.

    Returns:
        Function tools. "strict" is dropped: only Anthropic understands it here.
    """
    return [
        {
            "type": "function",
            "function": {
                "name": tool["name"],
                "description": tool["description"],
                "parameters": _strip_additional_properties(tool["input_schema"]),
            },
        }
        for tool in tools
    ]


def build_payload(kwargs: dict[str, Any], honors_tool_choice: bool = True) -> dict[str, Any]:
    """Translate the parameters of one Messages API call.

    Args:
        kwargs: what assistant.py or extract.py passed to create.
        honors_tool_choice: the provider obeys tool_choice "none". When it does not
            (Ollama), the tools are left out instead, so the model cannot ask for one.

    Returns:
        The JSON body of a chat completion. effort, betas and fallbacks have no
        counterpart and are left out.
    """
    payload: dict[str, Any] = {
        "model": kwargs["model"],
        "max_tokens": kwargs["max_tokens"],
        "messages": to_chat_messages(kwargs["system"], kwargs["messages"]),
    }
    forbidden = kwargs.get("tool_choice", {}).get("type") == "none"
    if "tools" in kwargs and not (forbidden and not honors_tool_choice):
        payload["tools"] = to_chat_tools(kwargs["tools"])
    if forbidden and honors_tool_choice:
        payload["tool_choice"] = "none"
    wanted = kwargs.get("output_config", {}).get("format")
    if wanted:
        schema = _strip_additional_properties(wanted["schema"])
        payload["response_format"] = {
            "type": "json_schema",
            "json_schema": {"name": "answer", "schema": schema},
        }
    return payload


def _arguments(raw: Any) -> dict[str, Any]:
    """Read the arguments of a tool call.

    Args:
        raw: a JSON string, or an object that the provider already decoded.

    Returns:
        The arguments.

    Raises:
        InvalidOutputError: they are not a JSON object.
    """
    if raw is None or raw == "":
        return {}
    try:
        arguments = json.loads(raw) if isinstance(raw, str) else raw
    except json.JSONDecodeError:
        # No detail: the arguments hold the model's rendering of user text.
        raise InvalidOutputError("tool arguments are not JSON") from None
    if not isinstance(arguments, dict):
        raise InvalidOutputError("tool arguments are not an object")
    return arguments


def _tool_use_block(call: Any, index: int) -> SimpleNamespace:
    """Translate one tool call of a reply.

    Args:
        call: a chat tool call.
        index: its position, used for an id when the provider sends none.

    Returns:
        A tool_use block.

    Raises:
        InvalidOutputError: the call or its arguments have the wrong shape.
    """
    function = call.get("function") if isinstance(call, dict) else None
    if not isinstance(function, dict):
        raise InvalidOutputError("tool call has the wrong shape")
    return SimpleNamespace(
        type="tool_use",
        id=call.get("id") or f"call_{index}",
        name=str(function.get("name", "")),
        input=_arguments(function.get("arguments")),
        extra_content=call.get("extra_content"),
    )


def _first_message(data: Any) -> tuple[dict[str, Any], dict[str, Any]]:
    """Find the first choice and its message.

    Args:
        data: the decoded JSON body.

    Returns:
        The choice and its message.

    Raises:
        InvalidOutputError: the body has no usable choice.
    """
    choices = data.get("choices") if isinstance(data, dict) else None
    choice = choices[0] if isinstance(choices, list) and choices else None
    message = choice.get("message") if isinstance(choice, dict) else None
    if not isinstance(message, dict):
        raise InvalidOutputError("the model API answer has no choice")
    return choice, message


def _token_count(usage: Any, key: str) -> int:
    """Read one token count.

    Args:
        usage: the usage object, if any.
        key: the field.

    Returns:
        The count, or 0 when it is missing or not a whole number.
    """
    value = usage.get(key) if isinstance(usage, dict) else None
    return value if isinstance(value, int) and not isinstance(value, bool) else 0


def parse_reply(data: Any) -> SimpleNamespace:
    """Translate a chat completion into a Messages API response.

    Args:
        data: the decoded JSON body.

    Returns:
        An object with model, stop_reason, content and usage, as the callers read them.

    Raises:
        InvalidOutputError: the body does not have the expected shape.
    """
    choice, message = _first_message(data)
    text, calls = message.get("content"), message.get("tool_calls") or []
    if (text is not None and not isinstance(text, str)) or not isinstance(calls, list):
        raise InvalidOutputError("the model API answer has the wrong shape")
    content = [SimpleNamespace(type="text", text=text)] if text else []
    content.extend(_tool_use_block(call, index) for index, call in enumerate(calls))
    # Some providers say "stop" even when the turn asks for tools.
    finish = choice.get("finish_reason")
    stop_reason = "tool_use" if calls else _STOP_REASONS.get(finish, finish)
    usage = data.get("usage")
    return SimpleNamespace(
        model=str(data.get("model", "unknown")),
        stop_reason=stop_reason,
        content=content,
        usage=SimpleNamespace(
            input_tokens=_token_count(usage, "prompt_tokens"),
            output_tokens=_token_count(usage, "completion_tokens"),
        ),
    )


class WholeReplyStream:
    """The part of the SDK's stream manager that assistant.stream_turn uses.

    The reply is requested without streaming and handed over as a single text event, so
    the chat page shows the answer at once instead of word by word.
    """

    def __init__(self, client: "ChatClient", kwargs: dict[str, Any]) -> None:
        """Remember the request. Nothing is sent until the "with" block starts.

        Args:
            client: sends the request.
            kwargs: Messages API parameters.
        """
        self._client = client
        self._kwargs = kwargs
        self._reply: SimpleNamespace | None = None

    def __enter__(self) -> "WholeReplyStream":
        """Send the request.

        Returns:
            This object.

        Raises:
            LLMError: the request failed.
            InvalidOutputError: the answer cannot be read.
        """
        self._reply = self._client.create(**self._kwargs)
        return self

    def __exit__(self, *exc_info: object) -> None:
        """Leave the block. There is no connection to close.

        Args:
            *exc_info: ignored.
        """

    def __iter__(self) -> Iterator[SimpleNamespace]:
        """Yield the text of the reply as one event.

        Returns:
            An iterator of "text" events, empty when the reply holds no text.
        """
        blocks = self.get_final_message().content
        return iter(
            [
                SimpleNamespace(type="text", text=block.text)
                for block in blocks
                if block.type == "text"
            ]
        )

    def get_final_message(self) -> SimpleNamespace:
        """Return the reply.

        Returns:
            The same shape create returns.

        Raises:
            RuntimeError: called outside the "with" block.
        """
        if self._reply is None:
            raise RuntimeError("the stream has not started")
        return self._reply


class ChatClient:
    """A client with the same `beta.messages` surface as the Anthropic SDK."""

    def __init__(
        self,
        base_url: str,
        api_key: str,
        http: httpx2.Client | None = None,
        honors_tool_choice: bool = True,
    ) -> None:
        """Store the endpoint.

        Args:
            base_url: the API root, such as http://localhost:11434/v1. It comes from
                configuration, never from the model.
            api_key: sent as a bearer token. Ollama ignores it.
            http: a client to use instead of a new one (tests pass a mock transport).
            honors_tool_choice: False for a provider that ignores tool_choice "none".
        """
        self._honors_tool_choice = honors_tool_choice
        self._url = f"{base_url.rstrip('/')}/chat/completions"
        self._headers = {"Authorization": f"Bearer {api_key}"}
        self._http = http or httpx2.Client(timeout=TIMEOUT, follow_redirects=False)
        # So call sites can keep writing client.beta.messages.
        self.beta = SimpleNamespace(messages=self)

    def stream(self, **kwargs: Any) -> WholeReplyStream:
        """Prepare a request in the shape of the SDK's stream manager.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            A context manager that sends the request when entered.
        """
        return WholeReplyStream(self, kwargs)

    def create(self, **kwargs: Any) -> SimpleNamespace:
        """Send one request.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            A Messages API shaped response.

        Raises:
            LLMError: the request failed or the status is not 2xx.
            InvalidOutputError: the answer cannot be read.
        """
        payload = build_payload(kwargs, self._honors_tool_choice)
        try:
            response = self._http.post(self._url, json=payload, headers=self._headers)
        except (httpx2.HTTPError, httpx2.InvalidURL) as error:
            # Only the class name: the message can hold the URL or the request.
            raise LLMError(f"model API unreachable: {type(error).__name__}") from None
        if not response.is_success:
            # The header first, as the standard says; Gemini sends the hint in the body instead.
            retry_after = parse_retry_after(response.headers.get("retry-after"))
            if retry_after is None and response.status_code == 429:
                retry_after = hinted_wait(response.text)
            raise LLMError(
                f"model API returned {response.status_code}", response.status_code, retry_after
            )
        try:
            data = response.json()
        except (ValueError, RecursionError):
            # ValueError covers bad JSON and bytes that are not UTF-8; RecursionError, deep
            # nesting. Neither message is passed on: both can quote the body.
            raise InvalidOutputError("the model API answer is not JSON") from None
        return parse_reply(data)
