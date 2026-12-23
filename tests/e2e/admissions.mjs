export const input = (team, changes) => ({
  ...Object.fromEntries(
    [
      'version',
      'category',
      'join_mode',
      'title',
      'description',
      'requirements',
      'time_type',
      'time_note',
      'start_at',
      'end_at',
      'weekday',
      'repeat_until',
      'location',
      'location_type',
      'deadline',
      'capacity',
      'external_count',
      'fee_type',
      'fee_note',
      'visibility',
      'extra',
      'tags',
    ].map((key) => [key, team[key]]),
  ),
  ...changes,
})

export async function edit(app, team, changes, expected) {
  const path = '/recruitments/' + team.id
  const body = input(team, changes)
  const impact = await app.api(1, path + '/preview-edit', body)
  return app.api(1, path, { ...body, preview_token: impact.token, confirm_changes: true }, 'PATCH', expected)
}

export async function invite(app, team, user, scope = 'SCHOOL') {
  await app.api(
    user,
    '/me/card',
    {
      action: 'PUBLISH',
      scope,
      categories: ['SPORT'],
      role: '球友',
      version: 0,
    },
    'PUT',
  )
  return app.api(1, '/recruitments/' + team.id + '/invitations', {
    role: '双打搭档',
    message: '一起来练球',
    user_id: String(100 + user),
    version: team.version,
  })
}

export function consent(terms) {
  return {
    terms_version: terms.version,
    review_token: terms.review_token,
    confirm_fee: true,
    confirm_terms: true,
    confirm_conflict: !!terms.conflicts?.length,
  }
}
