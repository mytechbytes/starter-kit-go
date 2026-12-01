// For parts that are drawn but not yet connected to anything. Each says so, so that nobody takes one for working (a
// two-step switch that protects nothing must not look as if it does). Remove the tag as each part is connected.
import { Status } from '@/components/app/page'
import { toast } from '@/lib/toast'

export const DesignOnly = () => <Status tone="plain">Design only</Status>

/** What the controls of such a part do. */
export const notConnected = () => toast.info('This is design only: nothing is connected to it yet.')
