name: "Ask a Question"
description: "Get help with usage, architecture, or development"
body:
  - type: markdown
    attributes:
      value: |
        ## Asking a Question
        
        Please search existing issues first — your question may already be answered.
  - type: textarea
    id: question
    attributes:
      label: Question
      description: "What would you like to know?"
      placeholder: "Describe your question..."
    validations:
      required: true
  - type: input
    id: version
    attributes:
      label: Version
      description: "Which version of Codex are you using?"
      placeholder: "e.g., main branch, commit hash"
