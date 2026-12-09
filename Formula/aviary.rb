# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.129'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.129/aviary_v1.0.129_darwin_arm64.tar.gz'
      sha256 '2ed6e5ce35b18a2d3c0287a8d6b17d48700f174a29eeeb146b5aadeed8d0fde4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.129/aviary_v1.0.129_darwin_amd64.tar.gz'
      sha256 '63895f03775e48754c9adb857b3c77283f9514861bc83d6c6bd3c8d94a21cdd1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.129/aviary_v1.0.129_linux_arm64.tar.gz'
      sha256 '85584780a7ea5929f79df29dd69924dd0e81516869ac99cf31e897175b70cd60'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.129/aviary_v1.0.129_linux_amd64.tar.gz'
      sha256 'dc6fa38b0cb1f7723ef7d8520c2b6f754e7bf6de1ff7e38c3641eba62b0fd969'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
