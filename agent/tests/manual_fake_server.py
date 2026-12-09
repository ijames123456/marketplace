"""The chat server with a scripted model, to try the web page without an API key.

Run the Go API first, then: uv run python tests/manual_fake_server.py
pytest does not collect this file. The session check and the catalog search are real;
only the model is fake.
"""

import sys
import time
from collections.abc import Iterator
from types import SimpleNamespace
from typing import Any

from fakes import FakeMessages, FakeStream, response, search_call, tool_turn

from marketplace_agent import server

ANSWER = "(คำตอบจำลอง) เจอหูฟังไร้สาย ราคา 1,890.00 บาท\nมีของพร้อมส่ง"


class SlowStream(FakeStream):
    """Waits between events, so the page visibly fills up."""

    def __iter__(self) -> Iterator[Any]:
        """Yield slowly.

        Yields:
            The events of the reply.
        """
        for event in super().__iter__():
            time.sleep(0.15)
            yield event


class LoopingMessages(FakeMessages):
    """Searches once, answers, and starts over for the next question."""

    def stream(self, **kwargs: Any) -> SlowStream:
        """Choose the turn from the conversation length.

        Args:
            **kwargs: Messages API parameters.

        Returns:
            A slow stream.
        """
        first = len(kwargs["messages"]) == 1
        reply = tool_turn(search_call("a", "headphones")) if first else response(ANSWER)
        return SlowStream(reply)


if __name__ == "__main__":
    fake = SimpleNamespace(beta=SimpleNamespace(messages=LoopingMessages()))
    sys.exit(server.main(lambda: fake))
