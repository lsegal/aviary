# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.95'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.95/aviary_v1.0.95_darwin_arm64.tar.gz'
      sha256 '9cc6ad4489edec64179056cdc691a35404d73bea97471a88b7f8a8714bd3a884'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.95/aviary_v1.0.95_darwin_amd64.tar.gz'
      sha256 '1313433c560f7fb3eddb8666a957a914ef3ad3bd3601d3c38ba591cf8ccbe3cc'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.95/aviary_v1.0.95_linux_arm64.tar.gz'
      sha256 'a99b57dcae8cf2f5f79ddf651d541abb348d3b483beabeb40fcdcec978bc2715'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.95/aviary_v1.0.95_linux_amd64.tar.gz'
      sha256 '667b99d46a06646719b9fc9de5d0b719a6e06780d8d79f3ef292a98edae093e2'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
