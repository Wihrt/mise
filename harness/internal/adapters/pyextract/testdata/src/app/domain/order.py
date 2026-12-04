from __future__ import annotations

from typing import TYPE_CHECKING, Optional

import json
from . import item
from .base import Entity
from .price import Price

if TYPE_CHECKING:
  from app.domain.other import Other


class Order(Entity):
  total: Price
  maybe: Optional[Price]
  either: item.Item | None
  items: list[item.Item]
  index: dict[str, Other]
  note: "Price"
  count: int


class _Private(Entity):
  pass
