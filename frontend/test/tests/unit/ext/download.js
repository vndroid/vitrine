import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import event from '../../../../src/js/lib/core/event.js';

const {test, assert} = scar;
const doc = global.window.document;
const {default: base} = await import('../../../../src/js/lib/view/base.js');

settings.download = {enabled: true};
doc.body.append(base.$topbar[0]);
await import('../../../../src/js/lib/ext/download.js');

const button = doc.getElementById('download');
const isShown = () => !button.classList.contains('hidden');

test('ext.download shows the button before the other tools', () => {
    assert.equal(button.parentNode, base.$tools[0]);
    assert.equal(button.previousSibling, null, 'the others and the breadcrumb keep their place');
    assert.equal(isShown(), false);
    event.pub('selection', [{absHref: '/a'}]);
    assert.equal(isShown(), true);
    event.pub('selection', []);
    assert.equal(isShown(), false);
});
