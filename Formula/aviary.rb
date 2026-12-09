# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.135'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.135/aviary_v1.0.135_darwin_arm64.tar.gz'
      sha256 '99028e2a2dc855dfb86f7bcd7f484527263ee3dd523453d6d34467df216ae37b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.135/aviary_v1.0.135_darwin_amd64.tar.gz'
      sha256 'e8591024da7552895d8e86a007fccbc0488228e34a6e5fad1285873bdddce738'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.135/aviary_v1.0.135_linux_arm64.tar.gz'
      sha256 '6fe38647a7192c2c1f10bc2285e53ba89c31c7e576bd5d897d8159e56d8a015b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.135/aviary_v1.0.135_linux_amd64.tar.gz'
      sha256 '8fbffd7f5276f5f8e4d398e27ad59ca4ed312f6e034b1eddc28247d0f99c347c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
