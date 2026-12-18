import { expect, it } from 'vitest'
import { scanFilename } from './scanFilename'

it.each([
  ['F:\\', 'F'],
  ['F:/', 'F'],
  ['f:', 'f'],
  ['F:\\Records\\', 'Records'],
  ['\\\\server\\share\\', 'share'],
  ['/mnt/Records', 'Records'],
])('names both list types for %s', (source, prefix) => {
  expect(scanFilename(source, false)).toMatch(new RegExp('^' + prefix + '-content-list-'))
  expect(scanFilename(source, true)).toMatch(new RegExp('^' + prefix + '-folder-list-'))
})
