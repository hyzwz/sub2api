import type { GroupPlatform, AccountPlatform } from './index'

// Compile-time only sanity checks for GitHub Copilot platform surface.
// This file is not imported by any runtime code; it exists so that
// `npm run typecheck` will fail if 'copilot' is not allowed by the
// platform union types.

// Group platform must accept 'copilot'
const groupPlatformCopilot: GroupPlatform = 'copilot'
void groupPlatformCopilot

// Account platform must accept 'copilot'
const accountPlatformCopilot: AccountPlatform = 'copilot'
void accountPlatformCopilot
