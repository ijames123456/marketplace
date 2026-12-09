"""Talk to an OpenAI-compatible chat endpoint (Ollama, Gemini) in the Messages API shape.

assistant.py and extract.py build Anthropic-style requests and read Anthropic-style
responses. This adapter translates both ways, so they do not know which model answers.
"""

import json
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
    """The model API failed. The message never holds the request or the response body."""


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


def build_payload(kwargs: dict[str, Any]) -> dict[str, Any]:
    """Translate the parameters of one Messages API call.

    Args:
        kwargs: what assistant.py or extract.py passed to create.

    Returns:
        The JSON body of a chat completion. effort, betas and fallbacks have no
        counterpart and are left out.
    """
    payload: dict[str, Any] = {
        "model": kwargs["model"],
        "max_tokens": kwargs["max_tokens"],
        "messages": to_chat_messages(kwargs["system"], kwargs["messages"]),
    }
    if "tools" in kwargs:
        payload["tools"] = to_chat_tools(kwargs["tools"])
    if kwargs.get("tool_choice", {}).get("type") == "none":
        payload["tool_choice"] = "none"
    wanted = kwargs.get("output_config", {}).get("format")
    if wanted:
        schema = _strip_additional_properties(wanted["schema"])
        payload["response_format"] = {
            "type": "json_schema",
            "json_schema": {"name": "answer", "schema": schema},
        }
    return payload


def _tool_use_block(call: dict[str, Any], index: int) -> SimpleNamespace:
    """Translate one tool call of a reply.

    Args:
        call: a chat tool call.
        index: its position, used for an id when the provider sends none.

    Returns:
        A tool_use block.

    Raises:
        InvalidOutputError: the arguments are not a JSON object.
    """
    function = call.get("function") or {}
    try:
        arguments = json.loads(function.get("arguments") or "{}")
    except json.JSONDecodeError:
        # No detail: the arguments hold the model's rendering of user text.
        raise InvalidOutputError("tool arguments are not JSON") from None
    if not isinstance(arguments, dict):
        raise InvalidOutputError("tool arguments are not an object")
    return SimpleNamespace(
        type="tool_use",
        id=call.get("id") or f"call_{index}",
        name=function.get("name", ""),
        input=arguments,
        extra_content=call.get("extra_content"),
    )


def parse_reply(data: Any) -> SimpleNamespace:
    """Translate a chat completion into a Messages API response.

    Args:
        data: the decoded JSON body.

    Returns:
        An object with model, stop_reason, content and usage, as the callers read them.

    Raises:
        InvalidOutputError: the body has no usable choice.
    """
    try:
        choice = data["choices"][0]
        message = choice["message"]
    except (KeyError, IndexError, TypeError):
        raise InvalidOutputError("the model API answer has no choice") from None
    content: list[SimpleNamespace] = []
    if message.get("content"):
        content.append(SimpleNamespace(type="text", text=message["content"]))
    calls = message.get("tool_calls") or []
    content.extend(_tool_use_block(call, index) for index, call in enumerate(calls))
    # Some providers say "stop" even when the turn asks for tools.
    finish = choice.get("finish_reason")
    stop_reason = "tool_use" if calls else _STOP_REASONS.get(finish, finish)
    usage = data.get("usage") or {}
    return SimpleNamespace(
        model=data.get("model", "unknown"),
        stop_reason=stop_reason,
        content=content,
        usage=SimpleNamespace(
            input_tokens=usage.get("prompt_tokens", 0),
            output_tokens=usage.get("completion_tokens", 0),
        ),
    )


class ChatClient:
    """A client with the same `beta.messages.create` surface as the Anthropic SDK."""

    def __init__(self, base_url: str, api_key: str, http: httpx2.Client | None = None) -> None:
        """Store the endpoint.

        Args:
            base_url: the API root, such as http://localhost:11434/v1. It comes from
                configuration, never from the model.
            api_key: sent as a bearer token. Ollama ignores it.
            http: a client to use instead of a new one (tests pass a mock transport).
        """
        self._url = f"{base_url.rstrip('/')}/chat/completions"
        self._headers = {"Authorization": f"Bearer {api_key}"}
        self._http = http or httpx2.Client(timeout=TIMEOUT, follow_redirects=False)
        # So call sites can keep writing client.beta.messages.
        self.beta = SimpleNamespace(messages=self)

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
        try:
            response = self._http.post(self._url, json=build_payload(kwargs), headers=self._headers)
        except httpx2.HTTPError as error:
            # Only the class name: the message can hold the URL or the request.
            raise LLMError(f"model API unreachable: {type(error).__name__}") from None
        if response.status_code != httpx2.codes.OK:
            raise LLMError(f"model API returned {response.status_code}")
        try:
            return parse_reply(response.json())
        except json.JSONDecodeError:
            raise InvalidOutputError("the model API answer is not JSON") from None
