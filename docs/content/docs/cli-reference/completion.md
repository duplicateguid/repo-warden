+++
title = "arc completion"
description = "Generate shell completion scripts."
icon = "terminal"
draft = false
toc = true
weight = 360
+++

## `arc completion <shell>`

Generate shell completion scripts. This is a built-in Cobra feature.

```bash
arc completion bash    # Bash
arc completion zsh     # Zsh
arc completion fish    # Fish
arc completion powershell  # PowerShell
```

The `task install-arcanum` workflow generates and installs bash completion. For manual setup:

```bash
# Bash
arc completion bash > ~/.config/arcanum/arc.completion
echo '[ -f ~/.config/arcanum/arc.completion ] && source ~/.config/arcanum/arc.completion' >> ~/.bashrc

# Zsh
arc completion zsh > "${fpath[1]}/_arc"

# Fish
arc completion fish > ~/.config/fish/completions/arc.fish
```
