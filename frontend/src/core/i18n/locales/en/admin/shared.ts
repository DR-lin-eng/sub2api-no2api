import accountLabels from './accounts.shared'
import overview from './overview'
import migration from './migration'
import channels from './channels'
import resources from './resources'
import audit from './audit'
import promptAudit from './promptAudit'
import cluster from './cluster'
import ingressRisk from './ingressRisk'
import egress from './egress'
import accountInspection from './accountInspection'
import stateDiagnostics from './stateDiagnostics'
import customModelConfig from './customModelConfig'
import commerce from './commerce'

export default {
  accounts: accountLabels,
  ...overview,
  migration,
  ...channels,
  ...resources,
  ...audit,
  ...promptAudit,
  ...cluster,
  ...ingressRisk,
  ...egress,
  customModelConfig,
  ...accountInspection,
  ...stateDiagnostics,
  commerce,
}
