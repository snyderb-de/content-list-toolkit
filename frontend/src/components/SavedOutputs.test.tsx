import { renderToStaticMarkup } from 'react-dom/server'
import { expect, it } from 'vitest'
import SavedOutputs from './SavedOutputs'

const both = { csvDeleted: false, outputPath: 'list-001.csv', csvPartCount: 2, xlsxPath: 'list-001.xlsx', xlsxPartCount: 2 }

it('shows only the workbook path after automatic CSV deletion', () => {
  const html = renderToStaticMarkup(<SavedOutputs result={{ ...both, csvDeleted: true }} />)
  expect(html).not.toContain('.csv')
  expect(html).not.toContain('CSV parts')
  expect(html).toContain('Deleted after Excel export')
  expect(html).toContain(both.xlsxPath)
  expect(html).toContain('XLSX parts')
})

it('shows both outputs when the CSV survives', () => {
  const html = renderToStaticMarkup(<SavedOutputs result={both} />)
  expect(html).toContain(both.outputPath)
  expect(html).toContain(both.xlsxPath)
  expect(html).not.toContain('Deleted')
})

it('shows only CSV for a CSV-only scan', () => {
  const html = renderToStaticMarkup(<SavedOutputs result={{ ...both, xlsxPath: '', xlsxPartCount: 0 }} />)
  expect(html).toContain(both.outputPath)
  expect(html).not.toContain('XLSX')
})
