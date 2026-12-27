+++
title = "arc completion"
description = "Generate shell completion scripts."
icon = "terminal"
draft = false
toc = true
weight = 360
tags = ["cli", "shell"]
+++

## `arc completion <shell>`

Prints a completion script for `bash`, `zsh`, `fish` or `powershell`. Every shell accepts `--no-descriptions` to leave out the descriptions.

```console
$ arc completion bash | head -1
# bash completion V2 for arc                                  -*- shell-script -*-
```

The bash script needs the `bash-completion` package. `task install-arcanum` sets up bash completion for you. To do it by hand:

```bash
# Bash
arc completion bash > ~/.config/arcanum/arc.completion
echo '[ -f ~/.config/arcanum/arc.completion ] && source ~/.config/arcanum/arc.completion' >> ~/.bashrc

# Zsh (needs compinit)
arc completion zsh > "${fpath[1]}/_arc"

# Fish
arc completion fish > ~/.config/fish/completions/arc.fish

# PowerShell (add to your profile to keep it)
arc completion powershell | Out-String | Invoke-Expression
```
