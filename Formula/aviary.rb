# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.249'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.249/aviary_v1.0.249_darwin_arm64.tar.gz'
      sha256 'd08d9b5d3a1ac0f3b536e5da0b4186c6030bcfbddd405e42f371b4e3d828093f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.249/aviary_v1.0.249_darwin_amd64.tar.gz'
      sha256 '722ce41a63a9ec0b6d1b77fb4fdc7ce4ad8ec91d3872cdeaad13efaacfbc47cb'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.249/aviary_v1.0.249_linux_arm64.tar.gz'
      sha256 '29819f3d14922b5e3afe39178d3338131d8147f0d791453c23edeaad5821a8c9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.249/aviary_v1.0.249_linux_amd64.tar.gz'
      sha256 'f511b59ab32eaf4da8c42333f8764aad9ef085802e87c97ef4657b56299a76c5'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
