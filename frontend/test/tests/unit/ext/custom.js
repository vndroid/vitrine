import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import event from '../../../../src/js/lib/core/event.js';

const {test, assert} = scar;
const doc = global.window.document;
const {default: base} = await import('../../../../src/js/lib/view/base.js');

settings.custom = {enabled: true};
doc.body.append(base.$mainrow[0]);
await import('../../../../src/js/lib/ext/custom.js');

const header = doc.getElementById('content-header');
const footer = doc.getElementById('content-footer');
const isShown = el => !el.classList.contains('hidden');
const custom = (top, bottom) => ({custom: {header: {content: top, type: 'html'}, footer: {content: bottom, type: 'md'}}});

test('ext.custom shows the content of the location', () => {
    doc.body.replaceChildren(base.$mainrow[0]);
    event.pub('location.changed', custom('<p>top</p>', '**bottom**'));
    assert.equal(isShown(header) && header.innerHTML, '<p>top</p>');
    assert.equal(isShown(footer) && footer.querySelector('strong').textContent, 'bottom');

    const el = header.firstChild;
    event.pub('location.changed', custom('<p>top</p>', '**bottom**'));
    assert.equal(header.firstChild, el, 'the same content stays');

    event.pub('location.refreshed', custom('<p>new</p>', null), [], []);
    assert.equal(header.textContent, 'new');
    assert.equal(isShown(footer), false);

    event.pub('location.changed', {});
    assert.equal(isShown(header) || isShown(footer), false, 'nothing of the folder before');
});
