import scar from 'scar';
import settings from '../../../../src/js/lib/core/settings.js';
import event from '../../../../src/js/lib/core/event.js';
import Item from '../../../../src/js/lib/model/item.js';
import base from '../../../../src/js/lib/view/base.js';

const {test, assert} = scar;
const doc = global.window.document;

test('ext.info does not show a file that is gone', async () => {
    const {info} = settings;
    settings.info = {enabled: true, show: true, qrcode: false};
    doc.body.replaceChildren(base.$mainrow[0]);
    await import('../../../../src/js/lib/ext/info.js');
    const label = () => doc.querySelector('#info .label').textContent;
    const size = () => doc.querySelector('#info .size').textContent;

    ['/info/a.txt', '/info/b.txt'].forEach(href => Item.get({href, time: 1, size: 1}));
    const folder = Item.get({href: '/info/', time: 1, managed: true, fetched: true});
    event.pub('location.changed', folder);
    assert.equal(label(), 'info');
    event.pub('item.mouseenter', Item.get('/info/a.txt'));
    Item.get({href: '/info/a.txt', size: 7});
    Item.remove('/info/b.txt');
    event.pub('location.refreshed', folder);
    assert.deepEqual([label(), size()], ['a.txt', '7 B']);
    Item.remove('/info/a.txt');
    event.pub('location.refreshed', folder);
    assert.equal(label(), 'info');
    event.pub('location.refreshed', folder);
    assert.equal(label(), 'info', 'the folder itself stays');

    Item.remove('/info/');
    settings.info = info;
});
