name: "General Issue"
description: "Open a general issue"
labels: ["triage"]
body:
  - type: markdown
    attributes:
      value: |
        ## ⚠️ Development Paused
        
        This project is currently not under active maintenance. See [SUPPORT.md](../SUPPORT.md) for details.
  - type: textarea
    id: description
    attributes:
      label: Description
      description: "Describe the issue."
    validations:
      required: true
