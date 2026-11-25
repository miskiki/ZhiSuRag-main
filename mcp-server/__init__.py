#!/usr/bin/env python3
"""
ZhiShu MCP Server Package

A Model Context Protocol server that provides access to the ZhiShu knowledge management API.
"""

__version__ = "1.1.1"
__author__ = "WeKnora Team"
__description__ = "ZhiShu MCP Server - Model Context Protocol server for ZhiShu API"

from weknora_mcp_server import WeKnoraClient, run

__all__ = ["WeKnoraClient", "run"]
