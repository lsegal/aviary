# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.147'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.147/aviary_v1.0.147_darwin_arm64.tar.gz'
      sha256 '83cada462dbf92def7cc3dd9b0a3bd0645b0a98c5e1cb19b7e40b410689ffa21'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.147/aviary_v1.0.147_darwin_amd64.tar.gz'
      sha256 'a2bb712772988c85731fbd3f3f648c8c3601371d63157849d632922dc6b5cb32'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.147/aviary_v1.0.147_linux_arm64.tar.gz'
      sha256 '9f888f9787d5730dddcf3b0b499a8d7147cbc9ee935a890fbdbec8ac27c4d5c8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.147/aviary_v1.0.147_linux_amd64.tar.gz'
      sha256 '011529ef3cf42a4ece2f2a165979808cbcbf8407a1bb1f15741cd5227a1a369c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
