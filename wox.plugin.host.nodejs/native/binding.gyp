{
  "targets": [{
    "target_name": "detached",
    "sources": ["detached.cc"],
    "defines": ["NAPI_VERSION=8", "NOMINMAX", "WIN32_LEAN_AND_MEAN"],
    "msvs_settings": {"VCCLCompilerTool": {"ExceptionHandling": 1}}
  }]
}
