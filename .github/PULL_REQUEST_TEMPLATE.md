name: Pull Request
description: "Propose a change to this project"
labels: []
body:
  - type: markdown
    attributes:
      value: |
        ## ⚠️ Development Paused
        
        This project is currently not accepting pull requests. See [CONTRIBUTING.md](../CONTRIBUTING.md) for details.
        
        If you've forked and made improvements, feel free to open a PR — we'll review it when development resumes.
  - type: textarea
    id: description
    attributes:
      label: Description
      description: "Briefly describe your changes."
    validations:
      required: true
  - type: dropdown
    id: type
    attributes:
      label: Type
      options:
        - Bug fix
        - New feature
        - Documentation
        - Refactor
        - Other
    validations:
      required: true
