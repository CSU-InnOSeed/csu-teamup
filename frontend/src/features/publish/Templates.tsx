import { useState } from 'react'
import { Link } from 'react-router'
import { student } from '../../shared/api'
import { useResource, useAction } from '../../shared/hooks'
import { categoryNames, dateLabel, type RecruitTemplate } from '../../shared/model'
import { Failure, Empty, Skeleton } from '../../shared/ui/Feedback'
import { Field } from '../../shared/ui/Field'
import { Section, Header } from '../../shared/ui/Layout'
import { Modal } from '../../shared/ui/Modal'

const path = '/me/templates'

export default function Templates() {
  const list = useResource<RecruitTemplate[]>(path)
  const [edit, setEdit] = useState<RecruitTemplate>()
  const action = useAction()
  return (
    <>
      <Header
        title="招募模板"
        back="/me"
        right={
          <Link className="link-button accent" to="/publish">
            发布新招募
          </Link>
        }
      />
      <main className="page stack">
        <p className="muted">个人模板 {list.data?.length || 0} / 20 · 只有你可见，不占草稿名额</p>
        <Failure error={list.error} retry={list.reload} />
        <Failure error={action.error} retry={list.reload} />
        {list.loading && <Skeleton />}
        {list.data?.length === 0 && (
          <Empty title="还没有模板" text="可从发布页或我发起的招募中保存常用内容。" />
        )}
        {list.data?.map((t) => (
          <Section key={t.id} title={t.name} className="stack">
            <p>{t.payload.title || '未填写标题'}</p>
            <small>
              {categoryNames[t.payload.category || ''] || '未选分类'} · 更新于 {dateLabel(t.updated_at)}
            </small>
            <div className="inline wrap">
              <Link className="button primary" to={'/publish?template=' + t.id}>
                使用模板
              </Link>
              <Link className="button" to={'/publish?template=' + t.id + '&edit=1'}>
                修改内容
              </Link>
              <button
                className="link-button"
                onClick={() => {
                  action.clear()
                  setEdit(t)
                }}
              >
                重命名
              </button>
              <button
                className="link-button danger"
                disabled={action.busy}
                onClick={() => {
                  if (window.confirm('确定删除模板「' + t.name + '」？已发布的队伍和独立草稿都会保留。'))
                    void action.run(async () => {
                      await student.getJson(path + '/' + t.id, {
                        method: 'DELETE',
                        body: { version: t.version },
                      })
                      list.reload()
                    })
                }}
              >
                删除
              </button>
            </div>
          </Section>
        ))}
        {edit && (
          <Modal title="重命名模板" onClose={() => setEdit(undefined)}>
            <form
              className="form-grid"
              onSubmit={(e) => {
                e.preventDefault()
                const name = String(new FormData(e.currentTarget).get('name') || '').trim()
                void action.run(async () => {
                  await student.getJson(path + '/' + edit.id, {
                    method: 'PATCH',
                    body: { name, version: edit.version },
                  })
                  setEdit(undefined)
                  list.reload()
                })
              }}
            >
              <Field label="模板名称">
                <input name="name" required maxLength={30} defaultValue={edit.name} />
              </Field>
              <Failure error={action.error} />
              <button className="button primary" disabled={action.busy}>
                确认重命名
              </button>
            </form>
          </Modal>
        )}
      </main>
    </>
  )
}
