# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.341'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.341/aviary_v1.0.341_darwin_arm64.tar.gz'
      sha256 'e94d69cdb812c39a310cd263fdf9bdcc0d27f49bf98cdc6394f0f1cc52e4f75e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.341/aviary_v1.0.341_darwin_amd64.tar.gz'
      sha256 'd62f0068662c28eda373e91bec592118d4b6dc96c9787b07c533ec8cac10a9ac'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.341/aviary_v1.0.341_linux_arm64.tar.gz'
      sha256 '601e3c3081ba3857c5c213b8a16bc3e0c95926d205d27c008b42333dbd0288a3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.341/aviary_v1.0.341_linux_amd64.tar.gz'
      sha256 '2b0359268ced647f4c6d8758b59b68ceb30af059e1ccf814972a7566f0c0c901'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
