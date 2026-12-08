"""Launcher fuzzy matching for plugin-owned content."""

from dataclasses import dataclass


@dataclass
class MatchStringsOption:
    query: str
    candidates: list[str]


@dataclass
class StringMatch:
    matched: bool
    score: int


@dataclass
class MatchStringsResult:
    matches: list[StringMatch]
