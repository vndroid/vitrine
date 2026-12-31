import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import event from '../../../../src/js/lib/core/event.js';

const {test, assert} = scar;
const doc = global.window.document;
const {default: base} = await import('../../../../src/js/lib/view/base.js');
const {default: notification} = await import('../../../../src/js/lib/view/notification.js');
const {default: server} = await import('../../../../src/js/lib/server.js');

settings.download = {enabled: true};
doc.body.append(base.$topbar[0]);
await import('../../../../src/js/lib/ext/download.js');
await import('./select.js');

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

test('ext.download tells why there is no package', () => {
    const {formRequest} = server;
    const {$el} = notification;
    let onError = null;
    server.formRequest = (data, fn) => {
        assert.equal(data.action, 'download');
        onError = fn;
    };
    event.pub('selection', [{absHref: '/a', label: 'a'}]);
    button.click();
    assert.equal($el.isHidden(), true, 'nothing to tell if it starts');
    for (const [err, name] of [['ERR_BUSY', 'dlBusy'], ['ERR_TOO_LARGE', 'dlTooLarge'], ['ERR_FAILED', 'dlFailed'], [null, 'dlFailed']]) {
        onError(err);
        assert.equal($el.isHidden(), false);
        assert.equal($el.find('p').attr('class'), 'l10n-' + name);
    }
    $el[0].click();
    assert.equal($el.isHidden(), true);
    event.pub('selection', []);
    server.formRequest = formRequest;
});
