name: Pull Request
description: "向本项目提交更改"
labels: []
body:
  - type: markdown
    attributes:
      value: |
        ## ⚠️ 开发已暂停
        
        本项目目前不接受 Pull Request。详情请参阅[贡献指南](../CONTRIBUTING.zh-CN.md)。
        
        如果您已经 fork 并做出了改进，欢迎提交 PR——我们会在开发恢复时审查。
  - type: textarea
    id: description
    attributes:
      label: 描述
      description: "简要描述你的更改。"
    validations:
      required: true
  - type: dropdown
    id: type
    attributes:
      label: 类型
      options:
        - Bug 修复
        - 新功能
        - 文档
        - 重构
        - 其他
    validations:
      required: true