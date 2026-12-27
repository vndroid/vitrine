import scar from 'scar';
import subtitles from '../../../../src/js/lib/ext/preview/subtitles.js';
import Item from '../../../../src/js/lib/model/item.js';

const {test, assert} = scar;
const win = global.window;
const doc = win.document;
const {findFiles, findDefault, decode, toVtt} = subtitles;
const file = label => ({label, type: (/\.(mp4|mkv)$/).test(label) ? 'vid-mp4' : 'txt'});

test('ext.subtitles finds the files of a video', () => {
    const find = (label, ...others) => findFiles(file(label), others.map(file)).map(({file: {label: name}, language, languages}) => [name, language, languages.length]);
    assert.deepEqual(find('film.mp4', 'film.srt', 'film.VTT', 'film.txt', 'film2.srt', 'films.srt', 'other.srt', 'film', 'film.en.txt'), [['film.VTT', '', 0], ['film.srt', '', 0]]);
    assert.deepEqual(
        find('film.mp4', 'film.en.srt', 'film.zh-TW.vtt', 'film.zh_cn.srt', 'film.eng.forced.srt', 'film.chs.srt', 'film.chs&eng.srt', 'film.commentary.srt', 'film.sdh.srt', 'film.constructor.srt', 'film.2.srt').map(([name, ...rest]) => [name.slice(5, -4), ...rest]),
        [['2', '', 0], ['chs&eng', 'zh-Hans', 2], ['chs', 'zh-Hans', 1], ['commentary', '', 0], ['constructor', '', 0], ['en', 'en', 1], ['eng.forced', 'en', 1], ['sdh', '', 0], ['zh-TW', 'zh-TW', 1], ['zh_cn', 'zh-CN', 1]]
    );
    // each part has its own
    assert.deepEqual(find('film.mp4', 'film.part2.mp4', 'film.part2.srt', 'film.part2.en.srt', 'film.srt'), [['film.srt', '', 0]]);
    assert.deepEqual(find('film.part2.mp4', 'film.mp4', 'film.part2.srt', 'film.srt'), [['film.part2.srt', '', 0]]);
    assert.equal(find('é.mp4'.normalize('NFC'), 'é.srt'.normalize('NFD')).length, 1);
    assert.equal(find('film.mp4', ...Array.from({length: 50}, (x, i) => `film.${i}.srt`)).length, 20);
});

test('ext.subtitles starts with the language of the page', () => {
    const choose = (page, ...names) => findDefault(findFiles(file('a.mp4'), names.map(name => file(name ? `a.${name}.srt` : 'a.srt'))), page).rest;
    assert.equal(choose('de', 'en', 'de', ''), 'de');
    assert.equal(choose('fr', 'en', 'de', ''), '');
    assert.equal(choose('zh-cn', 'cht', 'chs', 'en'), 'chs');
    assert.equal(choose('zh-tw', 'chs', 'cht', 'en'), 'cht');
    assert.equal(choose('zh-tw', 'zh-CN', 'zh-HK', ''), 'zh-HK');
    assert.equal(choose('zh-tw', 'en', 'chs'), 'chs', 'better than nothing');
    assert.equal(choose('pt-br', 'pt', 'en'), 'pt');
    assert.equal(choose('ko', 'en', 'ja'), 'en');
});

test('ext.subtitles converts SRT to WebVTT', () => {
    const srt = '\r\n1\r\n00:00:01,500 --> 00:00:03,250 X1:10 Y1:20\r\nHello <i>there</i>\r\n<font color="#ff0">yellow</font>\r\n\r\n' +
        '2\r\n0:01:02,5 --> 0:01:03,75\r\n{\\an8}top {\\pos(1,2)}<B>bold</B>\r\n\r\nstill the same\r\n\r\n' +
        '3\r\n01:02.003 --> 01:04.000\r\n1 < 2 & 3 --> <3 &amp; <script>x</script>\r\n42\r\n\r\n4\r\n100:00:00,000 --> 100:00:01,000\r\n\r\n5\r\n00:00:09,000 --> 00:00:10,000\r\nend';
    assert.equal(toVtt(srt), [
        'WEBVTT',
        '00:00:01.500 --> 00:00:03.250\nHello <i>there</i>\nyellow',
        '00:01:02.500 --> 00:01:03.750 line:0\ntop <b>bold</b>\nstill the same',
        '00:01:02.003 --> 00:01:04.000\n1 &lt; 2 &amp; 3 --&gt; &lt;3 &amp; x\n42',
        '00:00:09.000 --> 00:00:10.000\nend\n'
    ].join('\n\n'));
    assert.equal(toVtt(''), 'WEBVTT\n');
    assert.equal(toVtt('no subtitles\nat all'), 'WEBVTT\n');
});

test('ext.subtitles converts crafted files fast', () => {
    const time = '00:00:01,000 --> 00:00:02,000\n';
    for (const text of ['\n'.repeat(2e6), time + '{\\'.repeat(1e6), time + '<a'.repeat(1e6), time + ' '.repeat(2e6) + 'x', time + '1\n\n'.repeat(5e5), time.repeat(6e4), '&'.repeat(1e6)]) {
        const start = Date.now();
        toVtt(text);
        assert.equal(Date.now() - start < 2000, true, text.slice(0, 40));
    }
});

test('ext.subtitles guesses the encoding', () => {
    const bytes = (...list) => Uint8Array.from(list).buffer;
    assert.equal(decode(new global.TextEncoder().encode('\ufeff字幕').buffer, '', 'en'), '字幕');
    assert.equal(decode(bytes(0xff, 0xfe, 0x57, 0x5b), '', 'en'), '字');
    assert.equal(decode(bytes(0xfe, 0xff, 0x5b, 0x57), '', 'en'), '字');
    assert.equal(decode(bytes(0xd7, 0xd6, 0xc4, 0xbb), '', 'zh-cn'), '字幕');
    assert.equal(decode(bytes(0xa6, 0x72, 0xb9, 0xf5), 'zh-Hant', 'zh-cn'), '字幕', 'the name of the file counts first');
    assert.equal(decode(bytes(0xcf, 0xf0, 0xe8), '', 'ru'), 'При');
    assert.equal(decode(bytes(0x47, 0x72, 0xfc, 0xdf, 0x65), 'de', 'en'), 'Grüße');
});

// A player with these files next to its video, in a browser that knows text tracks.
const withPlayer = async (texts, fn) => {
    const {fetch} = win;
    const {createObjectURL, revokeObjectURL} = win.URL;
    const proto = win.HTMLTrackElement.prototype;
    const track = Reflect.getOwnPropertyDescriptor(proto, 'track');
    const item = Item.get({href: '/film/a.mp4', size: 1});
    const video = doc.createElement('video');
    const list = new win.EventTarget();
    const revoked = [];
    let count = 0;

    item.parent.isCurrentFolder = () => true;
    Object.keys(texts).forEach(href => Item.get({href, size: 100}));
    win.fetch = async href => ({ok: texts[href] !== null, arrayBuffer: async () => new global.TextEncoder().encode(texts[href]).buffer});
    win.URL.createObjectURL = blob => {
        assert.equal(blob.type, 'text/vtt');
        count += 1;
        return 'blob:' + count;
    };
    win.URL.revokeObjectURL = url => revoked.push(url);
    Reflect.defineProperty(proto, 'track', {configurable: true, get() {
        this.fake = this.fake || {};
        return this.fake;
    }});
    list[Symbol.iterator] = () => [...video.children].map(el => el.track)[Symbol.iterator]();
    Reflect.defineProperty(video, 'textTracks', {value: list});
    Reflect.defineProperty(video, 'readyState', {value: 1});
    try {
        await fn({item, video, list, revoked});
    } finally {
        win.fetch = fetch;
        Object.assign(win.URL, {createObjectURL, revokeObjectURL});
        Reflect.deleteProperty(proto, 'track');
        if (track) {
            Reflect.defineProperty(proto, 'track', track);
        }
    }
};
const srt = '1\n00:00:01,000 --> 00:00:02,000\ntext';

test('ext.subtitles adds the tracks to the player', async () => {
    const texts = {'/film/a.srt': srt, '/film/a.de.vtt': 'WEBVTT\n\n00:01.000 --> 00:02.000\nDeutsch', '/film/a.de.srt': srt, '/film/a.fr.srt': null};
    await withPlayer(texts, async ({item, video, revoked}) => {
        await subtitles.add(item, video, () => false);
        assert.equal(video.children.length, 0, 'the video was left');
        await subtitles.add(item, video, () => true);
        assert.deepEqual([...video.children].map(el => [el.label, el.srclang, el.track.mode]), [
            ['a.de.srt', 'de', 'disabled'], ['a.de.vtt', 'de', 'disabled'], ['a.srt', doc.documentElement.lang || 'en', 'showing']
        ]);
        await subtitles.add(item, video, () => true);
        assert.deepEqual(revoked, ['blob:1', 'blob:2', 'blob:3']);
    });
});

test('ext.subtitles shows one track, and then the choice of the visitor', async () => {
    await withPlayer({'/film/a.srt': srt, '/film/a.de.srt': srt}, async ({item, video, list}) => {
        await subtitles.add(item, video, () => true);
        const change = (...modes) => {
            [...video.children].forEach((el, idx) => {
                el.track.mode = modes[idx];
            });
            list.dispatchEvent(new win.Event('change'));
            return [...video.children].map(el => el.track.mode);
        };
        const count = video.children.length;
        const last = [...Array(count - 1).fill('disabled'), 'showing'];
        const first = ['showing', ...Array(count - 1).fill('disabled')];
        assert.deepEqual(change('showing', ...last.slice(1)), last, 'the browser added one');
        await new Promise(resolve => setTimeout(resolve, 1100));
        assert.deepEqual(change(...first), first);
    });
});
