import { createContext, useContext } from 'react'
import { categoryNames, type Category } from './model'

export const Categories = createContext<Category[]>([])

export function useCategoryName(code: string) {
  return useContext(Categories).find((category) => category.code === code)?.name || categoryNames[code] || code
}
