# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.207'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.207/aviary_v1.0.207_darwin_arm64.tar.gz'
      sha256 '1c6bf9a88ede758ba8c8ca7bd34c43b76a392842323671a510dfa8c85a6c0349'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.207/aviary_v1.0.207_darwin_amd64.tar.gz'
      sha256 'a5c6574be7e2ed4c3c0f27b7a95fa71b825326a3f2f41cab20c776abb0d92af9'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.207/aviary_v1.0.207_linux_arm64.tar.gz'
      sha256 '9bf92bb8ed8de0bd8cd15addea64bf1135348377f1655e5209464a756b5f4934'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.207/aviary_v1.0.207_linux_amd64.tar.gz'
      sha256 '470403b123d4e5dd88d279b87241441d70fb90357b3f4cfb3d9b4b34a2437f90'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
