// Full catalogue for tooling and tests. Runtime routes load the scopes independently.
import shared from './shared'
import accounts from './accounts'
import settings from './settings'
import ops from './ops'

export default { ...shared, ...accounts, ...settings, ...ops }
