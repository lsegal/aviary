# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.363'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.363/aviary_v1.0.363_darwin_arm64.tar.gz'
      sha256 'b77cc197b04dba036007c2e929094c0dde1f68476ce072258d3bde04c109ef45'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.363/aviary_v1.0.363_darwin_amd64.tar.gz'
      sha256 '46527a9873da0bfa96cd681c6eff71e785dfa9092951d0b260e6e19712dca4b1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.363/aviary_v1.0.363_linux_arm64.tar.gz'
      sha256 '766bc3b175969eed5a85677a218d50fd2f2dcc60621ba28f1888a946009f688f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.363/aviary_v1.0.363_linux_amd64.tar.gz'
      sha256 '78e735045d617e6ff28b478ffa85c9a1819c2435e9107553222eebc26addbfec'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
