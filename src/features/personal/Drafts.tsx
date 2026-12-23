import { Link } from 'react-router'
import { query, student } from '../../shared/api'
import { useAction, useResource } from '../../shared/hooks'
import { type Draft } from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header, Section } from '../../shared/ui/Layout'
import { When } from '../../shared/ui/When'

export function Drafts() {
  const data = useResource<Draft[]>('/me/drafts')
  const action = useAction()
  return (
    <>
      <Header
        title="草稿箱"
        back="/me"
        right={
          <Link className="button primary" to="/publish">
            新建草稿
          </Link>
        }
      />
      <main className="page stack">
        <Failure error={data.error} retry={data.reload} />
        <Failure error={action.error} />
        {data.loading && <Skeleton />}
        {data.data && !data.data.length && <Empty title="暂无草稿" />}
        {data.data?.map((item) => (
          <Section key={item.id} title={item.payload.title || '未命名草稿'}>
            <p className="muted">
              上次更新 <When date={item.updated_at} />
            </p>
            <div className="inline">
              <Link className="button" to={query('/publish', { draft: item.id })}>
                继续编辑
              </Link>
              <button
                className="link-button"
                disabled={action.busy}
                onClick={() => {
                  if (window.confirm('删除这份草稿？'))
                    void action.run(async () => {
                      await student.getJson('/me/drafts/' + item.id, {
                        method: 'DELETE',
                        body: { version: item.version },
                      })
                      data.reload()
                    })
                }}
              >
                删除
              </button>
            </div>
          </Section>
        ))}
      </main>
    </>
  )
}
