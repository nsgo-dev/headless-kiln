// Kiln toon shading for Unity's Universal Render Pipeline (URP 14 and later: Unity 2022.3 and Unity 6), written by kiln. It draws NSGo Game's cel shading, as kiln import -look toon previews it, from the shader pack's lookup textures: the band colours from kiln_toon_ramp, the rim from kiln_rim_lut, a stepped highlight, and the inverted-hull outline in a second pass.
// Import toon_ramp.png and rim_lut.png with Wrap Mode Clamp and mipmaps off. The main light is the key light; additional lights add their light above the ramp's shadow colour, so they add nothing where they do not reach. Ambient light comes from the scene's spherical harmonics, unbanded.
Shader "Kiln/Toon"
{
	Properties
	{
		kiln_base_color ("Base Color", Color) = (0.752941, 0.501961, 0.25098, 1)
		[NoScaleOffset] kiln_base_texture ("Base Texture", 2D) = "white" {}
		[NoScaleOffset] kiln_toon_ramp ("Toon Ramp", 2D) = "white" {}
		[IntRange] kiln_bands ("Bands", Range(2, 8)) = 4.0
		kiln_threshold ("Threshold", Range(-1, 0.999)) = 0.2
		kiln_softness ("Softness", Range(0, 1)) = 0.125
		kiln_ramp_v ("Ramp V", Range(0, 1)) = 0.25
		kiln_specular_color ("Specular Color", Color) = (1.0, 0.933333, 0.866667, 1)
		kiln_specular_size ("Specular Size", Range(0, 1)) = 0.375
		kiln_specular_smoothness ("Specular Smoothness", Range(0, 0.5)) = 0.0625
		[NoScaleOffset] kiln_rim_lut ("Rim LUT", 2D) = "black" {}
		kiln_rim_strength ("Rim Strength", Range(0, 1)) = 0.75
		kiln_outline_color ("Outline Color", Color) = (0.062745, 0.12549, 0.188235, 1)
		kiln_outline_width ("Outline Width (px)", Range(0, 64.0)) = 3.5
		kiln_alpha_cutoff ("Alpha Cutoff", Range(0, 1)) = 0.5
	}

	SubShader
	{
		Tags { "RenderType" = "Opaque" "RenderPipeline" = "UniversalPipeline" "Queue" = "Geometry" }

		HLSLINCLUDE
		#include "Packages/com.unity.render-pipelines.universal/ShaderLibrary/Core.hlsl"

		CBUFFER_START(UnityPerMaterial)
		float4 kiln_base_color;
		float kiln_bands;
		float kiln_threshold;
		float kiln_softness;
		float kiln_ramp_v;
		float4 kiln_specular_color;
		float kiln_specular_size;
		float kiln_specular_smoothness;
		float kiln_rim_strength;
		float4 kiln_outline_color;
		float kiln_outline_width;
		float kiln_alpha_cutoff;
		CBUFFER_END

		TEXTURE2D(kiln_base_texture);
		SAMPLER(sampler_kiln_base_texture);
		TEXTURE2D(kiln_toon_ramp);
		TEXTURE2D(kiln_rim_lut);
		// An inline sampler: Unity reads the filter and wrap mode from the name.
		SAMPLER(kiln_linear_clamp_sampler);

// kiln:core begin
// NSGo Game's cel shading (scenemodel's toon fragment stage), with the band colours read from the shader pack's toon_ramp.png instead of mixed from a shadow colour. The functions are members of a struct so that Unreal's Custom expressions, whose code is a function body, can declare them.
struct KilnToonCore
{
	float smooth_step(float e0, float e1, float x)
	{
		float t = saturate((x - e0) / max(e1 - e0, 0.00001));
		return t * t * (3.0 - 2.0 * t);
	}

	// ramp_u maps an unclamped N·L to the ramp's U, so the first band edge falls at threshold and the last at N·L 1, as NSGo Game remaps N·L before banding it.
	float ramp_u(float ndl, float bands, float threshold)
	{
		float n = max(bands, 2.0);
		return saturate(1.0 / n + (ndl - threshold) * ((n - 1.0) / n) / max(1.0 - threshold, 0.001));
	}

	// shadow_step is the share of a light a surface keeps at shadow visibility vis: a smoothstep across half visibility, so partly lit shadow-map texels cut no stripes into a band.
	float shadow_step(float vis, float softness)
	{
		float w = 0.1 + 0.8 * min(softness, 0.5);
		return smooth_step(0.5 - w, 0.5 + w, saturate(vis));
	}

	// specular_step is the cel highlight: pow(N·H, 32) stepped at 1 - size and softened by smoothness, nothing where N·L is not positive.
	float specular_step(float3 n, float3 l, float3 v, float size, float smoothness)
	{
		if (dot(n, l) <= 0.0)
		{
			return 0.0;
		}
		float3 hs = l + v;
		float hl = length(hs);
		if (hl <= 0.00001)
		{
			return 0.0;
		}
		float x = dot(n, hs / hl);
		if (x <= 0.0)
		{
			return 0.0;
		}
		float raw = pow(x, 32.0);
		float thr = 1.0 - size;
		if (smoothness <= 0.00001)
		{
			return raw >= thr ? 1.0 : 0.0;
		}
		return smooth_step(thr - smoothness, thr + smoothness, raw);
	}

	// outline_offset is the clip-space offset that moves a vertex width pixels along its projected normal clipN, the same in x and y on a viewport of size viewport; multiply it by the clip position's w.
	float2 outline_offset(float2 clipN, float2 viewport, float width)
	{
		float aspect = viewport.x / max(viewport.y, 1.0);
		float2 screenN = float2(clipN.x * aspect, clipN.y);
		float len = length(screenN);
		if (len <= 0.00001)
		{
			return float2(0.0, 0.0);
		}
		float2 dir = screenN / len;
		return float2(dir.x / aspect, dir.y) * (width * 2.0 / max(viewport.y, 1.0));
	}
};
// kiln:core end

		void kiln_clip(float2 uv)
		{
			if (kiln_alpha_cutoff > 0.0)
			{
				clip(kiln_base_color.a * SAMPLE_TEXTURE2D(kiln_base_texture, sampler_kiln_base_texture, uv).a - kiln_alpha_cutoff);
			}
		}
		ENDHLSL

		Pass
		{
			Name "KilnToonForward"
			Tags { "LightMode" = "UniversalForward" }
			Cull Back
			ZWrite On

			HLSLPROGRAM
			#pragma vertex kiln_vert
			#pragma fragment kiln_frag
			#pragma multi_compile _ _MAIN_LIGHT_SHADOWS _MAIN_LIGHT_SHADOWS_CASCADE
			#pragma multi_compile _ _ADDITIONAL_LIGHTS_VERTEX _ADDITIONAL_LIGHTS
			#pragma multi_compile_fragment _ _ADDITIONAL_LIGHT_SHADOWS
			#pragma multi_compile_fragment _ _SHADOWS_SOFT
			#pragma multi_compile _ _FORWARD_PLUS _CLUSTER_LIGHT_LOOP
			#pragma multi_compile_fog
			#include "Packages/com.unity.render-pipelines.universal/ShaderLibrary/Lighting.hlsl"

			struct KilnAttributes
			{
				float4 positionOS : POSITION;
				float3 normalOS : NORMAL;
				float2 uv : TEXCOORD0;
			};

			struct KilnVaryings
			{
				float4 positionCS : SV_POSITION;
				float3 positionWS : TEXCOORD0;
				float3 normalWS : TEXCOORD1;
				float2 uv : TEXCOORD2;
				float fogFactor : TEXCOORD3;
			};

			KilnVaryings kiln_vert(KilnAttributes input)
			{
				KilnVaryings output;
				VertexPositionInputs pos = GetVertexPositionInputs(input.positionOS.xyz);
				output.positionCS = pos.positionCS;
				output.positionWS = pos.positionWS;
				output.normalWS = TransformObjectToWorldNormal(input.normalOS);
				output.uv = input.uv;
				output.fogFactor = ComputeFogFactor(pos.positionCS.z);
				return output;
			}

			// kiln_light is the light of colour radiance, arriving along l with shadow visibility vis, that the surface reflects: the ramp's colour at the banded N·L times the base colour, and the stepped highlight. A light other than the key light adds only what lies above the ramp's shadow colour.
			float3 kiln_light(float3 n, float3 v, float3 l, float3 radiance, float vis, bool key, float3 base)
			{
				KilnToonCore k;
				float s = k.shadow_step(vis, kiln_softness);
				float u = min(k.ramp_u(dot(n, l), kiln_bands, kiln_threshold), s);
				// Unity's V runs up the image, whose top row is the ramp's first.
				float rampV = 1.0 - kiln_ramp_v;
				float3 ramp = SAMPLE_TEXTURE2D_LOD(kiln_toon_ramp, kiln_linear_clamp_sampler, float2(u, rampV), 0).rgb;
				if (!key)
				{
					ramp = max(ramp - SAMPLE_TEXTURE2D_LOD(kiln_toon_ramp, kiln_linear_clamp_sampler, float2(0.0, rampV), 0).rgb, 0.0);
				}
				return base * ramp * radiance + kiln_specular_color.rgb * radiance * (k.specular_step(n, l, v, kiln_specular_size, kiln_specular_smoothness) * s);
			}

			float3 kiln_additional_light(uint lightIndex, float3 positionWS, float3 n, float3 v, float3 base)
			{
				Light light = GetAdditionalLight(lightIndex, positionWS, half4(1, 1, 1, 1));
				return kiln_light(n, v, light.direction, light.color * light.distanceAttenuation, light.shadowAttenuation, false, base);
			}

			half4 kiln_frag(KilnVaryings input) : SV_Target
			{
				float4 base = kiln_base_color * SAMPLE_TEXTURE2D(kiln_base_texture, sampler_kiln_base_texture, input.uv);
				kiln_clip(input.uv);
				float3 n = normalize(input.normalWS);
				float3 v = GetWorldSpaceNormalizeViewDir(input.positionWS);
				Light mainLight = GetMainLight(TransformWorldToShadowCoord(input.positionWS));
				float3 color = SampleSH(n) * base.rgb;
				color += kiln_light(n, v, mainLight.direction, mainLight.color * mainLight.distanceAttenuation, mainLight.shadowAttenuation, true, base.rgb);
				// The rim LUT's rows run from N·L 1 at the top to 0 at the bottom; Unity's V runs up the image.
				float2 rimUV = float2(saturate(dot(n, v)), saturate(dot(n, mainLight.direction)));
				color += SAMPLE_TEXTURE2D_LOD(kiln_rim_lut, kiln_linear_clamp_sampler, rimUV, 0).rgb * kiln_rim_strength;
				#if defined(_ADDITIONAL_LIGHTS)
				InputData inputData = (InputData)0;
				inputData.positionWS = input.positionWS;
				inputData.normalizedScreenSpaceUV = GetNormalizedScreenSpaceUV(input.positionCS);
				uint pixelLightCount = GetAdditionalLightsCount();
				#if USE_FORWARD_PLUS || USE_CLUSTER_LIGHT_LOOP
				for (uint lightIndex = 0; lightIndex < min(URP_FP_DIRECTIONAL_LIGHTS_COUNT, MAX_VISIBLE_LIGHTS); lightIndex++)
				{
					color += kiln_additional_light(lightIndex, input.positionWS, n, v, base.rgb);
				}
				#endif
				LIGHT_LOOP_BEGIN(pixelLightCount)
					color += kiln_additional_light(lightIndex, input.positionWS, n, v, base.rgb);
				LIGHT_LOOP_END
				#endif
				color = MixFog(color, input.fogFactor);
				return half4(color, base.a);
			}
			ENDHLSL
		}

		Pass
		{
			Name "KilnToonOutline"
			Tags { "LightMode" = "SRPDefaultUnlit" }
			Cull Front
			ZWrite On

			HLSLPROGRAM
			#pragma vertex kiln_outline_vert
			#pragma fragment kiln_outline_frag
			#pragma multi_compile_fog

			struct KilnOutlineAttributes
			{
				float4 positionOS : POSITION;
				float3 normalOS : NORMAL;
				float2 uv : TEXCOORD0;
			};

			struct KilnOutlineVaryings
			{
				float4 positionCS : SV_POSITION;
				float2 uv : TEXCOORD0;
				float fogFactor : TEXCOORD1;
			};

			// The inverted hull NSGo Game draws around toon parts: each vertex pushed kiln_outline_width pixels (at the render target's height) along its projected normal, and only back faces drawn. It needs smooth normals across hard edges, or the hull splits there.
			KilnOutlineVaryings kiln_outline_vert(KilnOutlineAttributes input)
			{
				KilnToonCore k;
				KilnOutlineVaryings output;
				float4 clip = TransformObjectToHClip(input.positionOS.xyz);
				float2 clipN = mul((float3x3)GetWorldToHClipMatrix(), TransformObjectToWorldNormal(input.normalOS)).xy;
				clip.xy += k.outline_offset(clipN, _ScreenParams.xy, kiln_outline_width) * clip.w;
				output.positionCS = clip;
				output.uv = input.uv;
				output.fogFactor = ComputeFogFactor(clip.z);
				return output;
			}

			half4 kiln_outline_frag(KilnOutlineVaryings input) : SV_Target
			{
				kiln_clip(input.uv);
				return half4(MixFog(kiln_outline_color.rgb, input.fogFactor), 1.0);
			}
			ENDHLSL
		}

		Pass
		{
			Name "ShadowCaster"
			Tags { "LightMode" = "ShadowCaster" }
			ZWrite On
			ZTest LEqual
			ColorMask 0
			Cull Back

			HLSLPROGRAM
			#pragma vertex kiln_shadow_vert
			#pragma fragment kiln_shadow_frag
			#pragma multi_compile_vertex _ _CASTING_PUNCTUAL_LIGHT_SHADOW
			#include "Packages/com.unity.render-pipelines.universal/ShaderLibrary/Shadows.hlsl"

			// Set by URP for the light whose shadow map is drawn.
			float3 _LightDirection;
			float3 _LightPosition;

			struct KilnShadowAttributes
			{
				float4 positionOS : POSITION;
				float3 normalOS : NORMAL;
				float2 uv : TEXCOORD0;
			};

			struct KilnShadowVaryings
			{
				float4 positionCS : SV_POSITION;
				float2 uv : TEXCOORD0;
			};

			KilnShadowVaryings kiln_shadow_vert(KilnShadowAttributes input)
			{
				KilnShadowVaryings output;
				float3 positionWS = TransformObjectToWorld(input.positionOS.xyz);
				float3 normalWS = TransformObjectToWorldNormal(input.normalOS);
				#if _CASTING_PUNCTUAL_LIGHT_SHADOW
				float3 lightDirection = normalize(_LightPosition - positionWS);
				#else
				float3 lightDirection = _LightDirection;
				#endif
				float4 positionCS = TransformWorldToHClip(ApplyShadowBias(positionWS, normalWS, lightDirection));
				#if UNITY_REVERSED_Z
				positionCS.z = min(positionCS.z, UNITY_NEAR_CLIP_VALUE);
				#else
				positionCS.z = max(positionCS.z, UNITY_NEAR_CLIP_VALUE);
				#endif
				output.positionCS = positionCS;
				output.uv = input.uv;
				return output;
			}

			half4 kiln_shadow_frag(KilnShadowVaryings input) : SV_Target
			{
				kiln_clip(input.uv);
				return 0;
			}
			ENDHLSL
		}

		Pass
		{
			Name "DepthOnly"
			Tags { "LightMode" = "DepthOnly" }
			ZWrite On
			ColorMask R
			Cull Back

			HLSLPROGRAM
			#pragma vertex kiln_depth_vert
			#pragma fragment kiln_depth_frag

			struct KilnDepthAttributes
			{
				float4 positionOS : POSITION;
				float2 uv : TEXCOORD0;
			};

			struct KilnDepthVaryings
			{
				float4 positionCS : SV_POSITION;
				float2 uv : TEXCOORD0;
			};

			KilnDepthVaryings kiln_depth_vert(KilnDepthAttributes input)
			{
				KilnDepthVaryings output;
				output.positionCS = TransformObjectToHClip(input.positionOS.xyz);
				output.uv = input.uv;
				return output;
			}

			half4 kiln_depth_frag(KilnDepthVaryings input) : SV_Target
			{
				kiln_clip(input.uv);
				return half4(input.positionCS.z, 0, 0, 0);
			}
			ENDHLSL
		}
	}

	FallBack "Hidden/Universal Render Pipeline/FallbackError"
}
