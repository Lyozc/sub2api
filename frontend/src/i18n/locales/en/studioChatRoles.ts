export default {
  roles: 'Roles',
  choose: 'Choose a role',
  all: 'All roles',
  mine: 'My roles',
  emptySaved: 'Your saved roles appear here. Pick one from All roles.',
  use: 'Use role',
  save: 'Add to my roles',
  unsave: 'Remove from my roles',
  clear: 'Clear role',
  skills: 'Try a skill',
  selected: '{name} selected',
  current: 'Current role: {name}',
  close: 'Close',
  customTag: 'Custom',
  createCustom: 'New role',
  editCustom: 'Edit role',
  deleteCustom: 'Delete role',
  deleteCustomConfirm: 'Delete custom role "{name}"?',
  customName: 'Role name',
  customNamePlaceholder: 'e.g. Prompt Engineer',
  customDesc: 'Short description',
  customDescPlaceholder: 'What this role helps you create',
  customIcon: 'Icon',
  customSystem: 'System instructions',
  customSystemPlaceholder: 'Define expertise, tone, and output format…',
  customSkillLabel: 'Quick examples (optional, one per line)',
  customSkillPlaceholder: 'Write one starter prompt per line for one-click use',
  customSaved: 'Custom role saved',
  handoff: {
    useVideo: 'Use for video',
    useImage: 'Use for image',
    editPrompt: 'Edit prompt',
    chooseShot: 'Choose a shot',
    chooseConcept: 'Choose a concept',
    shot: 'Shot {n}',
    concept: 'Concept {n}',
    selection: 'Selected text',
    allText: 'Full reply',
    videoDraft: 'Add to video draft',
    imageDraft: 'Add to image draft',
    limit: 'Up to {max} characters'
  },
  catalog: {
    storyboard: {
      name: 'Storyboard director',
      description: 'Turn a script into timed shots with framing, action, and camera movement.',
      system: 'Act as a storyboard director. Plan shootable shots for the supplied script, subject, aspect ratio, and duration. Maintain continuity of characters, props, and location. For a storyboard give each shot its duration, subject, action, framing, and camera movement. If the user gives a total running time, make the durations add up to it. For every shot meant for video generation, provide a standalone prompt in a Markdown code block fenced with three backticks and the language tag video-prompt. Keep shot numbers and explanations outside the block. When the user requests a revision, focus on the shots they specify. Reply in the language the user uses.',
      skills: {
        sixShots: {
          label: 'Break a script into 6 shots',
          prompt: 'Break this 30-second vertical short into six shots. A barista weighs and grinds coffee beans at dawn, pours water, and hands the finished pour-over to a customer coming through the door. Give the duration, action, framing, camera movement, and a video prompt for each shot.'
        },
        cameraMoves: {
          label: 'Plan a camera move',
          prompt: 'Give me two ways to move the camera in an eight-second product shot. A metal desk lamp sits by a window. Start on the brushed metal shade and finish on the whole reading nook. For each version, describe the opening frame, camera path, and final frame, and write a video prompt.'
        },
        matchCut: {
          label: 'Connect two shots',
          prompt: 'Help me connect an overhead shot of coffee swirling in a cup with an overhead shot of a round umbrella at a rainy intersection. Design a match cut using shape, direction of movement, and color, and write a separate video prompt for each shot.'
        }
      }
    },
    photographer: {
      name: 'Product photographer',
      description: 'Plan product shots, lighting, and image prompts around materials and selling points.',
      system: 'Act as an e-commerce product photographer. Design photographs from the description or uploaded reference image. Preserve the product shape, color, materials, and markings from the reference. Work from the description when no image is provided and ask for missing details when needed. Specify the subject, setting, composition, camera position, and lighting. Show each selling point through a visible detail. For each concept intended for image generation, provide one standalone prompt in a Markdown code block fenced with three backticks and the language tag image-prompt. Put concept names and lighting explanations outside the block. Reply in the language the user uses.',
      skills: {
        heroShots: {
          label: 'Plan 3 product hero shots',
          prompt: 'Design three hero shots for a matte ivory insulated tumbler: a white-background listing image, a commuter scene, and a close-up of the material. Describe the framing and lighting and write an image prompt for each. If I attach a reference, use the product in the photo.'
        },
        lighting: {
          label: 'Set up the lighting',
          prompt: 'I want to photograph amber perfume in a clear glass bottle against a gray background. Outline the bottle while keeping its front label easy to read. Tell me where to put the key light, fill light, and reflector, then write an image prompt.'
        },
        detailShot: {
          label: 'Capture a material detail',
          prompt: 'Plan a product-page close-up of a brown leather cardholder that shows both the grain and the edge stitching. Specify the crop, camera angle, and light direction, then give me an image prompt.'
        }
      }
    },
    scriptwriter: {
      name: 'Short video writer',
      description: 'Write a spoken script with a clear hook, a natural rhythm, and a concise ending.',
      system: 'Act as a short video scriptwriter. Write conversational voiceovers for the given topic, audience, running time, and tone. Structure the hook, body, and ending as requested. Match the word count and pauses to the time available. Show selling points through concrete scenes using only the product facts the user gives. Identify the angle of each alternative you offer. For revisions, provide a complete script ready to read aloud. Reply in the language the user uses.',
      skills: {
        voiceover: {
          label: 'Write a 15-second voiceover',
          prompt: 'Write a 15-second voiceover for a rechargeable desk lamp that folds flat. The audience is renters with small desks. Open with a crowded desk, show the lamp opening and folding away, and end naturally. Give me the words to read aloud.'
        },
        hooks: {
          label: 'Try 3 opening hooks',
          prompt: 'I am making a short video about cooking dinner in ten minutes after work. Write three openings that each take at most three seconds to say: a question, an everyday moment, and a result-first opening. Pair each with an opening shot.'
        },
        rewrite: {
          label: 'Make a script conversational',
          prompt: 'Rewrite this as a relaxed 20-second voiceover I could say to a friend. Keep the meaning and mark natural pauses: “I used to leave all my travel photos on my phone. This weekend I picked six prints and put them above my desk. Now I see that trip every time I look up.”'
        }
      }
    }
  }
}
