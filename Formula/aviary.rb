# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.88'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.88/aviary_v1.0.88_darwin_arm64.tar.gz'
      sha256 '44edb6a490d4d46564bd3a0f17a4bdbd8e8eb795d04083638b0f02cde69fa6a6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.88/aviary_v1.0.88_darwin_amd64.tar.gz'
      sha256 'd7e9cbda4d50ae5c3116bd9c3a274c28e80ac39e5e02d8993b67524537ece981'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.88/aviary_v1.0.88_linux_arm64.tar.gz'
      sha256 'a0b966a95644c112bf4524f32da2e798b511c3ed2da8e2e617725cea7e62db6d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.88/aviary_v1.0.88_linux_amd64.tar.gz'
      sha256 'bb066f70d12303e23124746b61855da5b0c322b25cddc9c55d772dc40efba2ea'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
