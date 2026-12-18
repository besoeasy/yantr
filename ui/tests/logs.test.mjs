import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  filterLogLines,
  filteredLogText,
  isErrorLogLine,
  isWarningLogLine,
  logDownloadName,
  logLineSegments,
  loadLogPrefs,
  saveLogPrefs,
  splitLogLines,
} from '../src/lib/logs.js'
import { resetPanelMemoryStore } from '../src/lib/idb.js'

test('logDownloadName sanitizes container names', () => {
  assert.equal(logDownloadName('yantr-web_1'), 'yantr-web_1.log')
  assert.equal(logDownloadName('my container / web'), 'my-container-web.log')
  assert.equal(logDownloadName(''), 'container.log')
  assert.equal(logDownloadName('app.LOG'), 'app.LOG')
})

test('splitLogLines normalizes newlines and drops a trailing empty line', () => {
  assert.deepEqual(splitLogLines('one\r\ntwo\n'), ['one', 'two'])
  assert.deepEqual(splitLogLines(''), [])
  assert.deepEqual(splitLogLines('a\n\nb'), ['a', '', 'b'])
})

test('filterLogLines matches case-insensitively and reports counts', () => {
  const text = 'INFO ready\nERROR boom\nwarn error again\n'
  const all = filterLogLines(text, '   ')
  assert.equal(all.total, 3)
  assert.equal(all.matched, 3)
  const errs = filterLogLines(text, 'error')
  assert.deepEqual(errs.lines, ['ERROR boom', 'warn error again'])
  assert.equal(errs.total, 3)
  assert.equal(errs.matched, 2)
  assert.equal(errs.query, 'error')
  const none = filterLogLines(text, 'missing')
  assert.equal(none.matched, 0)
  assert.deepEqual(none.lines, [])
})

test('filterLogLines filters errors and warnings by severity', () => {
  const text = [
    'INFO server started',
    'level=error request failed',
    'WARN disk usage high',
    'plain stderr line',
    'fatal: crashed',
    'warning: deprecated',
  ].join('\n')
  const all = filterLogLines(text)
  assert.equal(all.errorCount, 2)
  assert.equal(all.warningCount, 2)
  assert.equal(isErrorLogLine('stderr plain output'), false)
  assert.equal(isWarningLogLine('WARN disk usage high'), true)
  assert.equal(isWarningLogLine('ERROR happened'), false)
  const errors = filterLogLines(text, '', 'error')
  assert.deepEqual(errors.lines, ['level=error request failed', 'fatal: crashed'])
  assert.equal(errors.severity, 'error')
  const warnings = filterLogLines(text, '', 'warning')
  assert.deepEqual(warnings.lines, ['WARN disk usage high', 'warning: deprecated'])
  const combined = filterLogLines(text, 'disk', 'warning')
  assert.deepEqual(combined.lines, ['WARN disk usage high'])
  assert.equal(combined.matched, 1)
  assert.equal(combined.total, 6)
})

test('logLineSegments highlights every case-insensitive occurrence', () => {
  assert.deepEqual(logLineSegments('Error at error', 'ERROR'), [
    { text: 'Error', match: true },
    { text: ' at ', match: false },
    { text: 'error', match: true },
  ])
  assert.deepEqual(logLineSegments('plain', ''), [{ text: 'plain', match: false }])
  assert.deepEqual(logLineSegments('', 'x'), [{ text: '', match: false }])
  assert.deepEqual(logLineSegments('aaa', 'aa'), [
    { text: 'aa', match: true },
    { text: 'a', match: false },
  ])
})

test('filteredLogText returns only lines matching severity and query', () => {
  const text = 'INFO ready\nERROR boom\nWARN slow\n'
  assert.equal(filteredLogText(text, 'boom'), 'ERROR boom')
  assert.equal(filteredLogText(text, '', 'warning'), 'WARN slow')
  assert.equal(filteredLogText(text, '', 'all'), 'INFO ready\nERROR boom\nWARN slow')
  assert.equal(filteredLogText(text, 'missing'), '')
})

test('loadLogPrefs and saveLogPrefs remember wrap and severity safely', async () => {
  resetPanelMemoryStore()
  assert.deepEqual(await loadLogPrefs(), { wrap: true, severity: 'all' })
  await saveLogPrefs({ wrap: false, severity: 'error' })
  assert.deepEqual(await loadLogPrefs(), { wrap: false, severity: 'error' })
  await saveLogPrefs({ wrap: 'no', severity: 'bogus' })
  assert.deepEqual(await loadLogPrefs(), { wrap: true, severity: 'all' })
})
