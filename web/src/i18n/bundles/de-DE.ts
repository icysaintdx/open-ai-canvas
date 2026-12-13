import { deDE } from "../messages/de-DE";
import { personalAppearanceMessages } from "../personal-appearance-messages";
import { personalAvatarMessages } from "../personal-avatar-messages";
import { membershipMessages } from "../membership-messages";
import { deDE as create } from "../messages/areas/create/de-DE";
import { deDE as library } from "../messages/areas/library/de-DE";
import { deDE as account } from "../messages/areas/account/de-DE";
import { deDE as canvasPage } from "../messages/areas/canvasPage/de-DE";
import { deDE as canvasA } from "../messages/areas/canvasA/de-DE";
import { deDE as canvasB } from "../messages/areas/canvasB/de-DE";
import { deDE as canvasC } from "../messages/areas/canvasC/de-DE";
import { deDE as drama } from "../messages/areas/drama/de-DE";
import { deDE as ecommerce } from "../messages/areas/ecommerce/de-DE";

export const bundle = {
    ...deDE,
    personalAppearance: personalAppearanceMessages["de-DE"],
    personalAvatar: personalAvatarMessages["de-DE"],
    membership: membershipMessages["de-DE"],
    create,
    library,
    account,
    canvasPage,
    canvasA,
    canvasB,
    canvasC,
    drama,
    ecommerce,
};
