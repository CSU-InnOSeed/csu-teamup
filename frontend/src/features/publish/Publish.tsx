import { Link, useLocation, useParams, useSearchParams } from 'react-router'
import { useResource } from '../../shared/hooks'
import {
  type Draft,
  type Me,
  type Recruitment,
  type Category,
  type RecruitInput,
  type RecruitTemplate,
} from '../../shared/model'
import { Empty, Failure, Skeleton } from '../../shared/ui/Feedback'
import { Header } from '../../shared/ui/Layout'
import { seekingDefaults } from './form'
import { Editor } from './Editor'

export default function Publish({ me, error, reloadMe }: { me?: Me; error?: Error; reloadMe: () => void }) {
  const location = useLocation()
  const [params] = useSearchParams()
  const { id } = useParams()
  const draftId = params.get('draft')
  const reuse = params.get('reuse')
  const template = params.get('template')
  const example = params.get('example')
  const category = params.get('category')
  const keyword = params.get('keyword')?.trim().slice(0, 40)
  const historical = useResource<Partial<RecruitInput>>(reuse ? '/recruitments/' + reuse + '/reuse' : null)
  const personal = useResource<RecruitTemplate[]>(template ? '/me/templates' : null)
  const initial = personal.data?.find((t) => t.id === template)
  const examples = useResource<Category[]>(example || category ? '/categories' : null)
  const selected = examples.data?.find((row) => row.code === category && row.enabled)
  const sample = examples.data?.find((t) => t.code === example && t.enabled)
  const drafts = useResource<Draft[]>(draftId && !id ? '/me/drafts' : null)
  const source = useResource<Recruitment>(id ? '/recruitments/' + id : null)
  const draft = drafts.data?.find((item) => item.id === draftId)
  if (!me || drafts.loading || source.loading || historical.loading || personal.loading || examples.loading)
    return (
      <>
        <Header title="发布招募" back="/" />
        <main className="page">
          {!me && error ? <Failure error={error} retry={reloadMe} /> : <Skeleton />}
        </main>
      </>
    )
  if (
    [id, draftId, reuse, template, example].filter(Boolean).length > 1 ||
    (reuse && !historical.data) ||
    (template && !initial) ||
    (example && !sample)
  ) {
    return (
      <>
        <Header title="发布新招募" back="/me/owned" />
        <main className="page stack">
          <Empty
            title="来源已清理、停用或当前无权复用"
            action={
              <Link className="button primary" to="/publish">
                空白发布
              </Link>
            }
          />
        </main>
      </>
    )
  }
  if (drafts.error || source.error || (id && !source.data?.capabilities.can_edit) || (draftId && !draft)) {
    return (
      <>
        <Header title="招募编辑" back={id ? '/recruitments/' + id : '/me/drafts'} />
        <main className="page">
          <Failure error={drafts.error || source.error} retry={id ? source.reload : drafts.reload} />
          <Empty title="当前招募或草稿无法编辑" />
        </main>
      </>
    )
  }
  return (
    <Editor
      key={location.key}
      draft={draft}
      source={source.data}
      entry={draft ? 'DRAFT' : reuse ? 'HISTORY' : initial ? 'TEMPLATE' : sample ? 'EXAMPLE' : 'BLANK'}
      me={me}
      reloadMe={reloadMe}
      origin={
        reuse
          ? '再次发布 · ' + historical.data?.title
          : initial
            ? (params.get('edit') ? '修改模板，完成后请点「保存为模板」 · ' : '个人模板 · ') + initial.name
            : sample
              ? sample.name + '示例'
              : undefined
      }
      initial={initial}
      seed={
        historical.data ||
        initial?.payload ||
        (sample
          ? { category: sample.code }
          : keyword || selected
            ? {
                ...(selected && { category: selected.code }),
                ...(selected?.code === 'COMPETITION' && params.get('seeking') === 'true' && seekingDefaults),
                ...(keyword && { title: keyword }),
              }
            : undefined)
      }
    />
  )
}
