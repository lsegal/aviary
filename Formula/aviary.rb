# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.278'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.278/aviary_v1.0.278_darwin_arm64.tar.gz'
      sha256 'f35b5c68ef1cb3bc7313d5ad375faf443b1f40c746f268aecb0d4db95ec8a359'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.278/aviary_v1.0.278_darwin_amd64.tar.gz'
      sha256 'e14ea5eb2a3b5b7418b21e3e13d4d62690207fccc70d1c50f00832149b0937e8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.278/aviary_v1.0.278_linux_arm64.tar.gz'
      sha256 'e7a5304dd01a71036715dc7913b495a77d45f3fbfb01998bdf15029751b2d92b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.278/aviary_v1.0.278_linux_amd64.tar.gz'
      sha256 '99aa2779618e734af72675e7e2a98ce3384abd8178ada73cb0169faf038e5ec9'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
