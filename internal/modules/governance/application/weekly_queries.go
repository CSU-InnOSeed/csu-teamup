package application

// Student resets use mail acceptance, the actual password-change receipt,
// and a successful subsequent login. No challenge IDs or addresses are stored.
const recoveryWeek = `SELECT count(DISTINCT e.user_id) AS sample,
 count(DISTINCT e.user_id) FILTER (WHERE EXISTS (
 SELECT 1 FROM notifications n JOIN events l ON l.user_id=n.user_id AND l.type='reset_login'
 WHERE n.type='PASSWORD_RESET' AND n.user_id=e.user_id AND n.created_at>=e.created_at
 AND l.created_at>=n.created_at AND l.created_at<=e.created_at+interval '30 minutes')) AS success
 FROM events e JOIN users u ON u.id=e.user_id AND NOT u.is_test
 WHERE e.created_at>=? AND e.created_at<? AND e.type='reset_delivered'`

const applicationsWeek = `WITH cohort AS (
 SELECT a.status,extract(epoch FROM a.decided_at-a.created_at)::float8 AS seconds,
 a.created_at<=now()-interval '24 hours' AS mature,
 a.status IN ('ACCEPTED','REJECTED') AS decided
 FROM applications a JOIN users u ON u.id=a.user_id AND NOT u.is_test
 WHERE a.created_at>=? AND a.created_at<? AND a.method='APPLICATION')
 SELECT count(*) FILTER(WHERE mature) AS sample,
 count(*) FILTER(WHERE mature AND decided AND seconds<=86400) AS success,
 count(*) FILTER(WHERE decided) AS resolved,
 count(*) FILTER(WHERE status='PENDING') AS pending,
 count(*) FILTER(WHERE status='WITHDRAWN') AS withdrawn,
 count(*) FILTER(WHERE status='INVALIDATED') AS invalidated,
 percentile_cont(0.5) WITHIN GROUP (ORDER BY seconds) FILTER(WHERE decided) AS median,
 percentile_cont(0.9) WITHIN GROUP (ORDER BY seconds) FILTER(WHERE decided) AS p90 FROM cohort`

const resumeWeek = `SELECT count(DISTINCT e.user_id) AS sample,
 count(DISTINCT e.user_id) FILTER(WHERE EXISTS(
 SELECT 1 FROM events v WHERE v.type='recruitment_view' AND v.user_id=e.user_id AND v.reference=e.reference
 AND v.created_at>=e.created_at AND v.created_at<=e.created_at+interval '24 hours')) AS success,
 count(*) FILTER(WHERE e.channel='ENDED') AS ended,
 count(*) FILTER(WHERE e.channel='UNAVAILABLE') AS unavailable
 FROM events e JOIN users u ON u.id=e.user_id AND NOT u.is_test
 WHERE e.created_at>=? AND e.created_at<? AND e.type='resume_target'`

const deliveryWeek = `SELECT j.kind,count(*) AS jobs,
 count(*) FILTER(WHERE j.attempts>0) AS attempted,
 count(*) FILTER(WHERE j.status='SENT') AS sent,
 count(*) FILTER(WHERE j.status='FAILED') AS failed,
 count(*) FILTER(WHERE j.status='UNCERTAIN') AS uncertain,
 count(*) FILTER(WHERE j.status='SKIPPED') AS skipped,
 percentile_cont(0.95) WITHIN GROUP(ORDER BY extract(epoch FROM j.updated_at-j.created_at)::float8)
 FILTER(WHERE j.status='SENT' AND j.group_key='' AND NOT j.quiet_delayed) AS p95
 FROM mail_tasks j JOIN users u ON u.id=j.user_id AND NOT u.is_test
 WHERE j.created_at>=? AND j.created_at<? GROUP BY j.kind ORDER BY j.kind`

const skipWeek = `SELECT j.kind,j.reason,count(*) AS total FROM mail_tasks j JOIN users u ON u.id=j.user_id AND NOT u.is_test
 WHERE j.created_at>=? AND j.created_at<? AND j.status='SKIPPED' GROUP BY j.kind,j.reason ORDER BY j.kind,j.reason`

const reportWeek = `WITH selected AS (SELECT ?::timestamptz AS lo,?::timestamptz AS hi)
 SELECT count(*) AS sample,count(*) FILTER(WHERE e.channel IN ('CREATED','MERGED')) AS success,
 (SELECT percentile_cont(0.5) WITHIN GROUP(ORDER BY extract(epoch FROM r.decided_at-r.created_at)::float8)
 FROM reports r, selected w WHERE r.object_type='CHAT' AND r.decided_at>=w.lo AND r.decided_at<w.hi) AS median
 FROM events e,selected w WHERE e.created_at>=w.lo AND e.created_at<w.hi AND e.type='chat_report'`

const invitationWeek = `SELECT count(*) AS sample,
 count(*) FILTER(WHERE i.status='ACCEPTED' AND i.decided_at<=i.expires_at) AS success,
 count(*) FILTER(WHERE i.status='WITHDRAWN') AS withdrawn,
 count(*) FILTER(WHERE i.status='DECLINED') AS declined,
 count(*) FILTER(WHERE i.status='FULL') AS full,
 count(*) FILTER(WHERE i.status IN ('PENDING','INVALIDATED') AND coalesce(i.decided_at,now())>=i.expires_at) AS expired
 FROM invitations i JOIN users u ON u.id=i.user_id AND NOT u.is_test
 WHERE i.created_at>=? AND i.created_at<?`

const subscriptionWeek = `WITH cohort AS (
 SELECT e.user_id,e.type FROM events e JOIN users u ON u.id=e.user_id AND NOT u.is_test
 WHERE e.created_at>=? AND e.created_at<? AND e.channel=? AND e.type IN ('subscription_view','subscription_saved'))
 SELECT count(*) AS sample,count(*) FILTER(WHERE saved) AS success FROM (
 SELECT user_id,bool_or(type='subscription_saved') AS saved FROM cohort GROUP BY user_id HAVING bool_or(type='subscription_view')) v`

const matchWeek = `SELECT count(DISTINCT n.user_id) AS sample,
 count(DISTINCT n.user_id) FILTER(WHERE EXISTS(SELECT 1 FROM events e JOIN applications a ON a.user_id=n.user_id AND a.recruitment_id=n.recruitment_id
 WHERE e.type='recruitment_view' AND e.user_id=n.user_id AND e.reference=n.recruitment_id
 AND e.created_at>=n.created_at AND a.created_at>=e.created_at AND a.created_at<=n.created_at+interval '7 days' AND a.method IN ('DIRECT','APPLICATION'))) AS success
 FROM notifications n JOIN users u ON u.id=n.user_id AND NOT u.is_test
 WHERE n.created_at>=? AND n.created_at<? AND n.type='SUBSCRIPTION_MATCH'`

const vacancyWeek = `SELECT count(*) AS sample,count(*) FILTER(WHERE filled) AS success,
 percentile_cont(0.5) WITHIN GROUP(ORDER BY extract(epoch FROM closed_at-created_at)::float8) FILTER(WHERE filled) AS median
 FROM wait_vacancies WHERE created_at>=? AND created_at<? AND mode=?`

// Membership intervals, not today's roster, determine who could respond at start.
const attendanceWeek = `SELECT count(*) AS sample,count(*) FILTER(WHERE a.status IN ('GOING','LEAVE') AND a.updated_at<o.start_at) AS success
 FROM occurrences o JOIN memberships m ON m.recruitment_id=o.recruitment_id AND m.joined_at<o.start_at AND (m.left_at IS NULL OR m.left_at>=o.start_at)
 JOIN users u ON u.id=m.user_id AND NOT u.is_test
 LEFT JOIN attendances a ON a.occurrence_id=o.id AND a.membership_id=m.id AND a.schedule_version=o.version
 WHERE o.start_at>=? AND o.start_at<? AND o.start_at<=now() AND o.status='SCHEDULED'`

// Ignore duplicate completion beacons for a single publication.
const publishWeek = `WITH attempts AS (
 SELECT DISTINCT ON(e.type,CASE WHEN e.type='editor_cancelled' THEN e.id ELSE e.reference::text END)
 e.channel,e.elapsed_seconds,CASE WHEN e.type='editor_cancelled' THEN 'CANCELLED' ELSE r.category END AS category
 FROM events e JOIN users u ON u.id=e.user_id AND NOT u.is_test
 LEFT JOIN recruitments r ON r.id=e.reference AND r.publisher_id=e.user_id
 WHERE e.created_at>=? AND e.created_at<? AND e.type IN ('editor_published','editor_cancelled')
 AND (r.id IS NOT NULL OR e.type='editor_cancelled')
 ORDER BY e.type,CASE WHEN e.type='editor_cancelled' THEN e.id ELSE e.reference::text END,e.created_at)
 SELECT category,channel,count(*) AS sample,percentile_cont(0.5) WITHIN GROUP(ORDER BY elapsed_seconds) AS median
 FROM attempts GROUP BY category,channel ORDER BY category,channel`
