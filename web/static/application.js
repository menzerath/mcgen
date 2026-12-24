// define all elements
const title = document.querySelector('input[name="title"]');
const text = document.querySelector('input[name="text"]');
const picker = document.getElementById('picker');
const icons = document.getElementById('icons');
const search = document.getElementById('search');
const achievement = document.getElementById('achievement');

const download = document.getElementById('download');

const boxURL = document.getElementById('out-url');
const boxHTML = document.getElementById('out-html');
const boxBB = document.getElementById('out-bb');

// handle input change by updating the image
title.oninput = updateImageAfterTimeout;
text.oninput = updateImageAfterTimeout;
icons.onchange = () => {
    updateImage();
    showSelectedIcon();
};

// close the picker after a mouse or touch choice, but not while arrow keys move through the icons
icons.onclick = function (event) {
    if (event.target.type === 'radio' && event.detail > 0) {
        closePicker();
    }
};
picker.onkeydown = function (event) {
    if (picker.open && (event.key === 'Escape' || (event.key === 'Enter' && event.target.type === 'radio'))) {
        event.preventDefault();
        closePicker();
    }
};

// narrow down the icons while typing, Enter picks the first match
search.oninput = filterIcons;
search.onkeydown = function (event) {
    if (event.key === 'Enter') {
        event.preventDefault();
        const first = icons.querySelector('label:not([hidden]) input');
        if (first) {
            first.click();
            closePicker();
        }
    }
};

function filterIcons() {
    const query = search.value.trim().toLowerCase().replaceAll('_', ' ');
    let matches = 0;
    for (const label of icons.children) {
        label.hidden = !label.title.toLowerCase().includes(query);
        matches += !label.hidden;
    }
    document.getElementById('no-icons').hidden = matches > 0;
}

// start every visit with the full list, scrolled to the current choice
picker.ontoggle = () => {
    if (!picker.open) {
        return;
    }
    search.value = '';
    filterIcons();
    icons.querySelector('input:checked')?.parentElement.scrollIntoView({ block: 'nearest' });
    // not on touch devices, where the keyboard would cover the icons
    if (matchMedia('(pointer: fine)').matches) {
        search.focus({ preventScroll: true });
    }
};

// also close it when clicking or tabbing somewhere else
document.addEventListener('click', event => {
    if (!picker.contains(event.target)) {
        picker.open = false;
    }
});
picker.addEventListener('focusout', event => {
    if (event.relatedTarget && !picker.contains(event.relatedTarget)) {
        picker.open = false;
    }
});

// the icon shown in the initial preview
let background = 'crafting_table';
loadIcons();

// automatically select input field content on click
title.onclick = title.select;
text.onclick = text.select;

// copy link box content to clipboard on click
boxURL.onclick = function () {
    copyURL(boxURL);
}
boxHTML.onclick = function () {
    copyURL(boxHTML);
}
boxBB.onclick = function () {
    copyURL(boxBB);
}

// fill the picker with one radio button per icon the backend knows
async function loadIcons() {
    try {
        const response = await fetch('api/v1/icons');
        if (!response.ok) {
            throw new Error(response.statusText);
        }
        const list = await response.json();
        for (const { name, image: source } of list) {
            const label = document.createElement('label');
            label.title = displayName(name);

            const radio = document.createElement('input');
            radio.type = 'radio';
            radio.name = 'background';
            radio.value = name;
            radio.checked = name === background;

            const image = document.createElement('img');
            image.src = source;
            image.alt = label.title;

            label.append(radio, image);
            icons.append(label);
        }
        showSelectedIcon();
    } catch (error) {
        document.getElementById('selected-name').textContent = 'Could not load the icons, please reload the page.';
    }
}

// turn a filename like flint_and_steel into "Flint and Steel"
function displayName(name) {
    if (name === 'tnt') {
        return 'TNT';
    }
    return name.split('_')
        .map(word => word === 'and' ? word : word[0].toUpperCase() + word.slice(1))
        .join(' ');
}

// show the current choice on the button which opens the picker
function showSelectedIcon() {
    const checked = icons.querySelector('input:checked');
    if (checked) {
        document.getElementById('selected-icon').src = checked.nextElementSibling.src;
        document.getElementById('selected-name').textContent = checked.parentElement.title;
    }
}

function closePicker() {
    picker.open = false;
    picker.querySelector('summary').focus();
}

// call updateImage after inputs stopped for 300ms
let inputTimeout = null;
function updateImageAfterTimeout() {
    clearTimeout(inputTimeout);
    inputTimeout = setTimeout(updateImage, 300);
}

// update image and boxes
function updateImage() {
    background = icons.querySelector('input:checked')?.value ?? background;
    achievement.src = `api/v1/achievement?background=${background}&title=${encodeURIComponent(title.value)}&text=${encodeURIComponent(text.value)}`;
    updateLinks();
}

// point the download link and the share boxes at the current image
function updateLinks() {
    download.href = achievement.src + '&output=download';

    boxURL.value = achievement.src;
    boxHTML.value = `<a href="${window.location.href}" target="_blank"><img src="${achievement.src}" alt="Minecraft Achievement" /></a>`;
    boxBB.value = `[url=${window.location.href}][img]${achievement.src}[/img][/url]`;
}

updateLinks();

// copy input field content to clipboard
function copyURL(input) {
    input.select();
    const label = input.parentElement.querySelector('span');
    const name = input.getAttribute('aria-label') + ':';
    navigator.clipboard.writeText(input.value).then(() => {
        label.textContent = 'Copied!';
        setTimeout(() => label.textContent = name, 1500);
    });
}
