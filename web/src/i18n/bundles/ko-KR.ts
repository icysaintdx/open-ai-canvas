import { koKR } from "../messages/ko-KR";
import { personalAppearanceMessages } from "../personal-appearance-messages";
import { personalAvatarMessages } from "../personal-avatar-messages";
import { membershipMessages } from "../membership-messages";
import { koKR as create } from "../messages/areas/create/ko-KR";
import { koKR as library } from "../messages/areas/library/ko-KR";
import { koKR as account } from "../messages/areas/account/ko-KR";
import { koKR as canvasPage } from "../messages/areas/canvasPage/ko-KR";
import { koKR as canvasA } from "../messages/areas/canvasA/ko-KR";
import { koKR as canvasB } from "../messages/areas/canvasB/ko-KR";
import { koKR as canvasC } from "../messages/areas/canvasC/ko-KR";
import { koKR as drama } from "../messages/areas/drama/ko-KR";
import { koKR as ecommerce } from "../messages/areas/ecommerce/ko-KR";

export const bundle = {
    ...koKR,
    personalAppearance: personalAppearanceMessages["ko-KR"],
    personalAvatar: personalAvatarMessages["ko-KR"],
    membership: membershipMessages["ko-KR"],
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
