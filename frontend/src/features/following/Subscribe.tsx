import { type Me } from '../../shared/model'
import { SubscriptionEditor } from './SubscriptionEditor'
import { readFilters } from './filters'

// The dialog must survive a refresh, a new preferred city or a change in result count.
export default function Subscribe({
  path,
  me,
  onClose,
  entry,
}: {
  path: string
  me: Me
  onClose: () => void
  entry?: 'EMPTY' | 'RESULTS'
}) {
  return <SubscriptionEditor initial={readFilters(path)} me={me} onClose={onClose} entry={entry} />
}
