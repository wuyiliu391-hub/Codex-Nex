name: "提问"
description: "获取使用、架构或开发方面的帮助"
body:
  - type: markdown
    attributes:
      value: |
        ## 提问
        
        请先搜索已有问题——你的问题可能已有答案。
  - type: textarea
    id: question
    attributes:
      label: 问题
      description: "你想了解什么？"
      placeholder: "描述你的问题..."
    validations:
      required: true
  - type: input
    id: version
    attributes:
      label: 版本
      description: "你使用的 Codex 版本？"
      placeholder: "例如：main 分支、commit hash"