import util from '../../util/index.js';
import event from '../../core/event.js';
import format from '../../core/format.js';
import server from '../../server.js';
const {dom, each, keys} = util;


// how often to ask a server that is busy (18 seconds)
const maxRetries = 10;

const round = value => String(Number(value.toFixed(1)));
const formatMm = value => round(value) + ' mm';
// like cameras do: 1/200, but 0.5
const formatExposure = seconds => (seconds < 0.25001 ? '1/' + Math.round(1 / seconds) : round(seconds)) + ' s';

const getFields = ({camera, lens, taken, exposure, aperture, iso, focalLength, focalLength35}) => ({
    Camera: camera,
    Lens: lens,
    // the clock of the camera, shown as it is: without a zone it counts as local
    Taken: taken && format.formatDate(new Date(taken).getTime()),
    Aperture: aperture && 'f/' + round(aperture),
    Exposure: exposure && formatExposure(exposure),
    ISO: iso && String(iso),
    Focal: focalLength && formatMm(focalLength),
    Focal35: focalLength35 && Math.abs(focalLength35 - (focalLength || 0)) >= 1 && formatMm(focalLength35)
});

// Resolves to what the camera wrote about a photo, or to null.
const load = (item, isWanted) => {
    return server.requestPatiently({action: 'get', photo: item.absHref}, isWanted, maxRetries).then(json => {
        return json && json.photo && keys(json.photo).length ? json.photo : null;
    });
};

// The values come from the file: they are only ever set as text.
const create = info => {
    const $el = dom('<dl class="photo-fields"></dl>');
    each(getFields(info), (value, name) => {
        if (value) {
            const $name = dom('<dt></dt>').appTo($el);
            if (name === 'ISO') {
                $name.text(name);
            } else {
                $name.addCls('l10n-photo' + name);
            }
            dom('<dd></dd>').text(value).appTo($el);
        }
    });
    event.pub('l10n.refresh', $el);
    return $el;
};


export default {
    load,
    create
};
