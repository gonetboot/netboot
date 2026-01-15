// SPDX-License-Identifier: Apache-2.0

// Words that are easy to tell somebody over the phone, and to write down.
const WORDS = `
  acorn agate almond amber anchor apple apron arrow aspen atlas autumn badge bagel bamboo banjo barley barrel basil basket
  beacon beaver berry birch bison blanket blossom bonnet bottle boulder branch brass bread breeze brick bridge bronze brook
  broom brush bucket butter button cabin cactus camel candle canoe canvas canyon carbon cargo carpet carrot castle cedar
  cello chalk cherry chestnut chimney cider cinnamon circle citrus cliff clock cloud clover coast cobalt coffee comet
  compass copper coral corner cotton cradle crane crayon cricket crystal curtain daisy delta desert diamond dolphin donkey
  dragon eagle easel echo elbow ember engine falcon feather fern ferry fiddle field finch flame flint flute forest fossil
  fountain galaxy garden garlic garnet ginger glacier globe goose granite grape gravel guitar hammer hammock harbor harvest
  hazel heron hickory honey horizon hornet igloo indigo iris island ivory jacket jasmine jelly jigsaw juniper kayak kettle
  kite kitten ladder lagoon lantern laurel lava lemon lentil lilac lily linen lizard lobster locket lotus lumber magnet
  mango maple marble marigold meadow melon mirror mitten mocha mountain muffin mustard napkin nectar needle nickel noodle
  nutmeg oasis oatmeal ocean olive onion opal orange orbit orchard orchid otter oyster paddle panda paper parrot parsley
  peach peanut pearl pebble pencil pepper piano pickle pigeon pillow planet pocket pollen pony poplar poppy potato prairie
  prism pumpkin puzzle quartz quilt rabbit radish raven ribbon river robin rocket saddle saffron salmon sandal sapphire
  satin scarf shadow silver sparrow spiral spruce stone summit sunset syrup teapot thimble thistle thunder tiger timber
  toast tomato topaz trumpet tulip tunnel turtle valley vanilla velvet violet violin waffle walnut walrus whistle willow
  window winter yellow zebra zenith
`
  .trim()
  .split(/\s+/);

// passphrase makes up a password for somebody else, who changes it when they first sign in: maple-harbor-lantern-cedar.
// Until then it holds because an account locks after a few wrong ones.
export function passphrase(): string {
  return Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) => WORDS[n % WORDS.length]).join("-");
}
