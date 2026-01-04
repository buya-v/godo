# Claude Code Configuration

This directory contains configuration files for Claude Code integration.

## Structure

```
.claude/
├── settings.json              # Project settings (shared via git)
├── settings.local.json        # Personal settings (gitignored)
├── commands/                  # Custom slash commands
│   ├── feature.md            # /feature - implement new features
│   ├── fix.md                # /fix - fix bugs
│   ├── add-types.md          # /add-types - improve type annotations
│   └── review.md             # /review - code review
├── rules/                     # Conditional rules by file type
│   ├── typescript.md         # Rules for *.ts, *.tsx files
│   ├── golang.md             # Rules for *.go files
│   └── python.md             # Rules for *.py files
└── agents/                    # Specialized subagents
    └── type-checker.md       # Agent for type safety assistance
```

## Quick Start

1. **Open project in VS Code** with Claude Code extension installed
2. **Start a conversation** - Claude automatically loads this configuration
3. **Use custom commands**:
   - `/feature <description>` - Implement a new feature
   - `/fix <bug description>` - Fix a bug
   - `/add-types <file or pattern>` - Add/improve type annotations
   - `/review <file or pattern>` - Code review

## Personal Settings

Copy `settings.local.json.template` to `settings.local.json` for personal preferences:

```bash
cp settings.local.json.template settings.local.json
```

This file is gitignored and won't affect teammates.

## Key Features

### Auto-formatting
Files are automatically formatted after edits:
- Go files → `gofmt`
- TypeScript/TSX → `prettier`
- Python → `black`

### Protected Files
Claude cannot read or modify:
- `.env` and `.env.*` files
- Files in `secrets/` directory
- Any file with "credentials" or "secret" in the name

### Type Safety Focus
All commands and rules emphasize type safety, which is especially helpful for:
- Ensuring explicit type annotations
- Avoiding `any` types
- Proper null/undefined handling

## Customization

### Adding Commands
Create a new `.md` file in `commands/`:
```markdown
# My Command

Do something with: $ARGUMENTS

## Steps
1. First step
2. Second step
```

Use with: `/my-command <arguments>`

### Adding Rules
Create a new `.md` file in `rules/` with YAML frontmatter:
```markdown
---
paths: "src/api/**/*.ts"
---

# API Rules

Your rules here...
```

## More Information

- [Claude Code Documentation](https://code.claude.com/docs)
- [CLAUDE.md Guide](https://claude.com/blog/using-claude-md-files)
- [Hooks Configuration](https://claude.com/blog/how-to-configure-hooks)
