name: "常规问题"
description: "提交一个常规问题"
labels: ["triage"]
body:
  - type: markdown
    attributes:
      value: |
        ## ⚠️ 开发已暂停
        
        本项目目前未处于活跃维护状态。详情请参阅[支持文档](../SUPPORT.zh-CN.md)。
  - type: textarea
    id: description
    attributes:
      label: 描述
      description: "描述你的问题。"
    validations:
      required: true