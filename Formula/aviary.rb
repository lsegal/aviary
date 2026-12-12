# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.170'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.170/aviary_v1.0.170_darwin_arm64.tar.gz'
      sha256 'af2b1b662ff1803efdf49d90d3c5eeb11ebf84e23154d5cba4deedd1c98ecbac'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.170/aviary_v1.0.170_darwin_amd64.tar.gz'
      sha256 'e1db18c8071d2c7c5bc24c418397300128ee069fdec1da1c5ee7e6fc662576b7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.170/aviary_v1.0.170_linux_arm64.tar.gz'
      sha256 'bef61afffd4ff64bef5fc5b0f76584e5cb3a579bf06449fac35368a6b06bb7a0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.170/aviary_v1.0.170_linux_amd64.tar.gz'
      sha256 'c21458a5499da07e42cdefac26f5163a4359084cb6de25d68d4846ae3d0d12bc'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
