import test from 'node:test';
import assert from 'node:assert/strict';
import {
  isPreviewableAttachment,
  resolveAttachmentFileType,
  slicePreviewText,
} from './attachmentPreview.ts';

test('text pagination preserves Unicode characters across page boundaries', () => {
  const text = 'abc🧪def';
  const pages = [slicePreviewText(text, 1, 4), slicePreviewText(text, 2, 4)];
  assert.equal(pages.join(''), text);
  assert.ok(pages.every(page => page.isWellFormed()));
});

test('resolveAttachmentFileType prefers explicit file_type', () => {
  assert.equal(resolveAttachmentFileType('report.PDF', '.pdf'), 'pdf');
  assert.equal(resolveAttachmentFileType('report.PDF', ''), 'pdf');
});

test('isPreviewableAttachment requires id and supported type', () => {
  assert.equal(isPreviewableAttachment({ id: 'doc-1', file_name: 'notes.md' }), true);
  assert.equal(isPreviewableAttachment({ file_name: 'notes.md' }), false);
  assert.equal(isPreviewableAttachment({ id: 'doc-1', file_name: 'archive.zip' }), false);
});
