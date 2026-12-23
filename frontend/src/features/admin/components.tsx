import { type ReactNode } from 'react'

export function AdminTitle({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <header className="spread admin-heading">
      <h1>{title}</h1>
      {children}
    </header>
  )
}

export function Table({ headings, children }: { headings: string[]; children: ReactNode }) {
  return (
    <div className="table-wrap">
      <table>
        <thead>
          <tr>
            {headings.map((heading) => (
              <th scope="col" key={heading}>
                {heading}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  )
}
