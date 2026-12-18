import type { ScanDonePayload } from '../types'

type Outputs = Pick<ScanDonePayload, 'csvDeleted' | 'outputPath' | 'csvPartCount' | 'xlsxPath' | 'xlsxPartCount'>

export default function SavedOutputs({ result }: { result: Outputs }) {
  return <>
    {!result.csvDeleted && <>
      <div className="stat-row"><span className="stat-row-label">CSV</span><span className="stat-row-value">{result.outputPath}</span></div>
      <div className="stat-row"><span className="stat-row-label">CSV parts</span><span className="stat-row-value">{result.csvPartCount}</span></div>
    </>}
    {result.xlsxPath && <>
      <div className="stat-row"><span className="stat-row-label">XLSX</span><span className="stat-row-value">{result.xlsxPath}</span></div>
      <div className="stat-row"><span className="stat-row-label">XLSX parts</span><span className="stat-row-value">{result.xlsxPartCount}</span></div>
    </>}
    {result.csvDeleted && <div className="stat-row"><span className="stat-row-label">CSV</span><span className="stat-row-value">Deleted after Excel export</span></div>}
  </>
}
